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
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

const (
	mainName     = "main"
	clientLifeFD = 4 // The first file after the owner lock.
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
func take(conn net.Conn, opcode byte, room *reception, attached attachment, stopping *halt) {
	// Only commands wait for boot. A stop is served at any step.
	switch opcode {
	case control.CommandOp:
		room.serve(stopping.stopped, conn)
	case graceOp:
		takeGraceful(conn, attached, stopping)
	default:
		handleRequest(conn, opcode, stopping.request)
	}
}

// takeGraceful reads the grace period and the signal of a stop on conn,
// acknowledges the stop, and then ends the main process and the machine.
func takeGraceful(conn net.Conn, attached attachment, stopping *halt) {
	var request [2]byte

	_ = conn.SetReadDeadline(time.Now().Add(answerLimit))

	_, err := io.ReadFull(conn, request[:])
	if err != nil {
		return
	}

	_, _ = conn.Write([]byte{graceOp})

	grace := time.Duration(request[0]) * time.Second

	go attached.endMain(stopping, byteSignal(request[1]), grace)
}

// endMain sends signal to a main process that has started, and KILL once grace
// is over, and then stops the machine. One that hasn't started never does. A
// later stop sends nothing, and only brings the KILL nearer.
func (a attachment) endMain(stopping *halt, signal string, grace time.Duration) {
	if grace <= 0 {
		stopping.endGrace()
	} else {
		time.AfterFunc(grace, stopping.endGrace)
	}

	if stopping.asked.Swap(true) {
		return
	}

	if a.claimed == nil || !a.claimed.CompareAndSwap(false, true) {
		// A process with leave to start gets its signal once it can take one.
		if a.claimed != nil {
			select {
			case <-stopping.mainSet:
			case <-stopping.stopped.Done():
			case <-stopping.graceOver:
			}
		}

		end := stopping.main.Load()
		if end != nil {
			(*end)(signal)
		}
	}

	stopping.stop()
}

// endProcess sends signal, and KILL once graceOver closes. It returns when the
// process has ended, or a moment after the KILL.
func endProcess(
	graceOver <-chan struct{}, send sendFunc, ended <-chan struct{}, signal string,
) {
	select {
	case <-graceOver:
	default:
		if insistUntil(graceOver, send, ended, signal) {
			return
		}
	}

	insistFor(send, ended, signalKill, killWait)
}

// insistUntil is [insist] until over closes.
func insistUntil(
	over <-chan struct{}, send sendFunc, ended <-chan struct{}, signal string,
) bool {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		select {
		case <-over:
			cancel()
		case <-ctx.Done():
		}
	}()

	return insist(ctx, send, ended, signal)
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

type sendFunc func(ctx context.Context, signal string) bool

// abandon stops the main process once the worker that waits for it is gone, and
// then stops the VM. It returns at once if the worker never closes its end.
func (a attachment) abandon(first string, send sendFunc, ended <-chan struct{}) {
	<-a.gone

	if !insistFor(send, ended, first, disconnectGrace) {
		insistFor(send, ended, signalKill, killLimit)
	}

	a.turnOff()
}

// insistFor is [insist] for at most limit.
func insistFor(send sendFunc, ended <-chan struct{}, signal string, limit time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	return insist(ctx, send, ended, signal)
}

// insist sends signal until ended closes or limit ends, and reports whether
// ended closed.
func insist(limit context.Context, send sendFunc, ended <-chan struct{}, signal string) bool {
	go func() {
		for limit.Err() == nil && !send(limit, signal) {
			select {
			case <-ended:
				return
			case <-limit.Done():
				return
			case <-time.After(followDelay):
			}
		}
	}()

	select {
	case <-ended:
		return true
	case <-limit.Done():
		return false
	}
}

// sender sends signals to the main process in guest. One that still starts gets
// its signal after that.
func sender(guest Session) sendFunc {
	return func(ctx context.Context, signal string) bool {
		var params guestv1.SignalParams

		params.Container, params.Signal = new(mainName), guestv1.SignalName(signal)
		_, err := guest.Signal(ctx, params)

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
		if hasClient {
			go attached.abandon(first, sender(guest), exit.ended)
		}

		if plan.Managed {
			end := func(signal string) {
				endProcess(stopping.graceOver, sender(guest), exit.ended, signal)
			}
			stopping.main.Store(&end)
			close(stopping.mainSet)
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
