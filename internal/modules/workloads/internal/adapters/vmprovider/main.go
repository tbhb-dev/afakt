// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// ErrProxyMemory is the error of a session whose workload proxy was ended for its memory.
var ErrProxyMemory = errors.New("the workload proxy took more memory than it may, so it was ended")

const (
	mainName = "main"

	signalTerminate = "TERM"
	signalKill      = "KILL"
)

var (
	errScratch  = errors.New("it holds data, and the guest would format it")
	errVMEnded  = errors.New("the VM ended by itself")
	errVMFailed = errors.New("the VM failed: the guest's kernel may have crashed")
)

// mainGate decides what comes first for the main process: its start, or a stop that
// keeps it from ever starting.
type mainGate struct{ claimed atomic.Bool }

// start says whether the main process may start.
func (g *mainGate) start() bool { return g.claimed.CompareAndSwap(false, true) }

// killWait is how long a main process has to end after KILL at such a stop.
const killWait = 2 * time.Second

// take serves one request that has presented the workload's key.
func take(
	conn net.Conn, opcode byte, room *reception, gate *mainGate,
	records *recorder, stopping *halt,
) {
	// Only commands wait for boot. A stop is served at any step.
	switch opcode {
	case control.CommandOp:
		room.serve(stopping.stopped, conn)
	case adoptOp:
		takeAdoption(conn, records)
	case graceOp:
		takeGraceful(conn, gate, records, stopping)
	default:
		handleRequest(conn, opcode, stopping.request)
	}
}

// takeGraceful reads a stop on conn and acknowledges it, unless it comes from a
// worker that the workload doesn't listen to. Then it ends the main process and
// the machine.
func takeGraceful(conn net.Conn, gate *mainGate, records *recorder, stopping *halt) {
	sender, accepted := accept(conn, records)
	if !accepted {
		return
	}

	_, _ = conn.Write([]byte{graceOp})

	grace := min(max(time.Duration(sender.Grace)*time.Second, 0), workloads.MaxTerminationGrace)

	// The worker that asks ends this program once grace and stopSlack are over.
	// After a limit it waits for the patch too, which then keeps its own time.
	if !sender.Limit {
		time.AfterFunc(grace+stopSlack-patchReserve, stopping.lapse)
	}

	go gate.endMain(stopping, grace)
}

// endMain ends a main process that has started within grace, and then stops the
// machine. One that hasn't started never does.
func (g *mainGate) endMain(stopping *halt, grace time.Duration) {
	if !g.claimed.CompareAndSwap(false, true) {
		end := stopping.main.Load()
		if end != nil {
			(*end)(grace)
		}
	}

	stopping.stop()
}

// endProcess sends TERM, and KILL once grace is over. It returns when the process
// has ended, or a moment after the KILL.
func endProcess(send sendFunc, ended <-chan struct{}, grace time.Duration) {
	if grace > 0 && insist(send, ended, signalTerminate, grace) {
		return
	}

	insist(send, ended, signalKill, killWait)
}

type sendFunc func(signal string, deadline time.Time) bool

// insist sends signal until ended closes or limit is over, and reports whether
// ended closed.
func insist(send sendFunc, ended <-chan struct{}, signal string, limit time.Duration) bool {
	deadline := time.Now().Add(limit)

	go func() {
		for time.Now().Before(deadline) && !send(signal, deadline) {
			select {
			case <-ended:
				return
			case <-time.After(followDelay):
			}
		}
	}()

	select {
	case <-ended:
		return true
	case <-time.After(limit):
		return false
	}
}

// sender sends signals to the main process in guest. One that still starts gets
// its signal after that. TERM gets there once, however many ends ask for it: each
// one after the first only waits its grace period, and then kills.
func sender(guest Session) sendFunc {
	var terminating atomic.Bool

	return func(signal string, deadline time.Time) bool {
		if signal == signalTerminate && !terminating.CompareAndSwap(false, true) {
			return true
		}

		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		defer cancel()

		var params guestv1.SignalParams

		params.Container, params.Signal = new(mainName), guestv1.SignalName(signal)
		_, err := guest.Signal(ctx, params)

		if err != nil && signal == signalTerminate {
			terminating.Store(false) // It didn't get there, so it's due again.
		}

		return err == nil
	}
}

// finishGuest runs the signed-in guest under its own lifetime. bootErr still
// reports whether the boot was canceled before the room opened.
type finishGuest func(
	machine hypervisor.VM, guest Session, exit mainExit, over, output <-chan struct{}, bootErr func() error,
) error

func (plan boot) finish(room *reception, stopping *halt) finishGuest {
	return func(
		machine hypervisor.VM, guest Session, exit mainExit, over, output <-chan struct{}, bootErr func() error,
	) error {
		send := sender(guest) // One for all ends, so that TERM goes once.

		stopping.records = plan.records

		if plan.Managed {
			end := func(grace time.Duration) { endProcess(send, exit.ended, grace) }
			stopping.main.Store(&end)
		}

		router, err := control.NewRouter(guest, slog.Default())
		room.router = router

		if err == nil {
			err = bootErr()
		}

		if err != nil {
			return errors.Join(err)
		}

		close(room.ready)

		go stopAfterExit(exit.tried, over, output, stopping.stop)

		return supervise(machine, guest, stopping, os.Stderr)
	}
}

// unasked is the error of an end that nobody asked for. A VM that ended by itself
// takes its guest's connection along, so it explains any other reason.
func unasked(why error, exit workloads.VMExit) error {
	switch exit.Reason { //nolint:exhaustive // Any other end was asked for.
	case workloads.VMFailed:
		why = errVMFailed
	case workloads.VMStopped:
		why = errVMEnded
	}

	return fmt.Errorf("%w: %w", errEnded, why)
}

func recordProcess(dir string, pid int) error {
	record, err := process.Identity(context.Background(), pid)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, processRecord), []byte(record), privateFile)
	}

	return errors.Join(err)
}

// stageImages runs in the supervisor, in the workload directory. The caller has
// already fetched the images, so it starts no program.
func (plan boot) stageImages() (boot, error) {
	err := os.WriteFile("pid", []byte(strconv.Itoa(os.Getpid())), privateFile)
	if err != nil {
		return plan, errors.Join(err)
	}

	plan, err = plan.finished(".")
	if err != nil {
		return plan, err
	}

	data, err := os.ReadFile(imageSettings)
	if err == nil {
		err = errors.Join(json.Unmarshal(data, &plan.Image))
	}

	return plan, err
}

// formatsDisk reports whether the first boot formats disk, a workload's own
// copy of template.
func (plan boot) formatsDisk(template, disk string) (bool, error) {
	err := statMark(filepath.Join(plan.Templates, template))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return blankDisk(disk)
}

// firstBootScript returns the kernel argument that formats each named blank disk
// before /init runs, or empty when no disk needs formatting. Nothing may follow it.
func firstBootScript(disks []string) string {
	if len(disks) == 0 {
		return ""
	}

	if len(disks) == 1 && disks[0] == workDisk {
		return FirstBoot
	}

	var format strings.Builder
	for _, disk := range disks {
		fmt.Fprintf(&format,
			`d=$(/guest disk %s); `+
				`LD_LIBRARY_PATH=/base/lib:/base/usr/lib /base/sbin/mkfs.ext4 -qF -J size=64 $d; `,
			disk)
	}

	return ` rdinit=/bin/busybox -- sh -c "` +
		`set -eu; b=/bin/busybox; ` +
		`$b mount -t proc none /proc; $b mount -t sysfs sys /sys; $b mount -t devtmpfs dev /dev; ` +
		`base=$(/guest disk base); ` +
		`$b mount -t erofs -o ro $base /base; ` +
		format.String() +
		`$b umount /base; $b umount /dev; $b umount /sys; $b umount /proc; ` +
		`exec /init"`
}

// scratchArgument lets the guest format the scratch disk at path without reading
// all of it first. It refuses a disk with data anywhere on it.
func scratchArgument(path string) (string, error) {
	empty, err := blankDisk(path)
	if err == nil && !empty {
		err = fmt.Errorf("scratch disk %s: %w", path, errScratch)
	}

	if err != nil {
		return "", err
	}

	return " afakt.scratch.blank=1", nil
}
