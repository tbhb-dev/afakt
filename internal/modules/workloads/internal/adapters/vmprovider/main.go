// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// ErrProxyMemory is the error of a session whose workload proxy was ended for its memory.
var ErrProxyMemory = errors.New("the workload proxy took more memory than it may, so it was ended")

const (
	mainName = "main"
	// disconnectGrace is what a main process has to end after TERM once the
	// worker that waits for it is gone.
	disconnectGrace = 10 * time.Second
	// killLimit is how long it then has to end after KILL. A guest may pause for
	// 30 seconds and go on, so the machine isn't turned off before that.
	killLimit = 30 * time.Second

	signalTerminate = "TERM"
	signalHangup    = "HUP"
	signalKill      = "KILL"
)

var (
	errScratch  = errors.New("it holds data, and the guest would format it")
	errVMEnded  = errors.New("the VM ended by itself")
	errVMFailed = errors.New("the VM failed: the guest's kernel may have crashed")
)

// attachment is the supervisor's end of the worker that started it.
type attachment struct {
	gone <-chan struct{} // Closes when that worker is gone, however it went.
	// turnOff ends the machine, after a save if the guest still takes one.
	turnOff func()
	// claimed goes to what happens first: the main process starts, or the
	// worker that waits for it is gone.
	claimed *atomic.Bool
	// access is what the worker gave for the workload API.
	access handover.Access //exhaustruct:optional
}

// attach watches life, a pipe that ends when the worker does. discard runs if
// that happens before the main process has started.
func attach(life io.Reader, discard, turnOff func()) attachment {
	gone, claimed := make(chan struct{}), new(atomic.Bool)

	go func() {
		_, _ = io.Copy(io.Discard, life)

		if claimed.CompareAndSwap(false, true) {
			discard()
		}

		close(gone)
	}()

	return attachment{gone: gone, turnOff: turnOff, claimed: claimed}
}

// killWait is how long a main process has to end after KILL at such a stop.
const killWait = 2 * time.Second

// take serves one request that has presented the workload's key.
func take(
	conn net.Conn, opcode byte, room *reception, attached attachment,
	records *recorder, stopping *halt,
) {
	// Only commands wait for boot. A stop is served at any step.
	switch opcode {
	case control.CommandOp:
		room.serve(stopping.stopped, conn)
	case adoptOp:
		takeAdoption(conn, records)
	case graceOp:
		takeGraceful(conn, attached, records, stopping)
	default:
		handleRequest(conn, opcode, stopping.request)
	}
}

// takeGraceful reads a stop on conn and acknowledges it, unless it comes from a
// worker that the workload doesn't listen to. Then it ends the main process and
// the machine.
func takeGraceful(conn net.Conn, attached attachment, records *recorder, stopping *halt) {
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

	go attached.endMain(stopping, grace)
}

// endMain ends a main process that has started within grace, and then stops the
// machine. One that hasn't started never does.
func (a attachment) endMain(stopping *halt, grace time.Duration) {
	if a.claimed == nil || !a.claimed.CompareAndSwap(false, true) {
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

// attachClient watches life for the worker that waits for the main process.
func attachClient(life io.Reader, client Client, stopping *halt) attachment {
	return attach(life, func() {
		if client.Remove {
			stopping.force()
		}

		stopping.stop()
	}, stopping.stop)
}

// start says whether the main process may start.
func (a attachment) start() bool {
	return a.claimed == nil || a.claimed.CompareAndSwap(false, true)
}

type sendFunc func(signal string, deadline time.Time) bool

// abandon stops the main process once the worker that waits for it is gone, and
// then stops the VM. It returns at once if the worker never closes its end.
func (a attachment) abandon(first string, send sendFunc, ended <-chan struct{}) {
	<-a.gone

	if !insist(send, ended, first, disconnectGrace) {
		insist(send, ended, signalKill, killLimit)
	}

	a.turnOff()
}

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

func (plan boot) finish(room *reception, attached attachment, stopping *halt) finishGuest {
	hasClient := plan.Client != nil

	first := signalTerminate
	if plan.Spec.Streams.Terminal != "" {
		first = signalHangup
	}

	return func(
		machine hypervisor.VM, guest Session, exit mainExit, over, output <-chan struct{}, bootErr func() error,
	) error {
		send := sender(guest) // One for all ends, so that TERM goes once.

		if hasClient {
			go attached.abandon(first, send, exit.ended)
		}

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

// formatsWork reports whether the first boot formats disk, a workload's own
// copy of the workspace disk.
func (plan boot) formatsWork(disk string) (bool, error) {
	err := statMark(filepath.Join(plan.Templates, workspaceDisk))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return blankDisk(disk)
}

// firstBoot ends args with the script that formats disk, a workload's own copy
// of the workspace disk, if that is marked new and the copy is blank. Nothing
// may follow it.
func (plan boot) firstBoot(args, disk string) (string, error) {
	format, err := plan.formatsWork(disk)
	if err != nil || !format {
		return args, err
	}

	return args + FirstBoot, nil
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
