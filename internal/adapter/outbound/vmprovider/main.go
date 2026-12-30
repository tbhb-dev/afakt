// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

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
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
	"go.tbhb.dev/afakt/internal/driver/process"
)

const (
	clientLifeFD = 4 // The first file after the owner lock.
	// disconnectGrace is what a main process has to end after TERM once the
	// command that waits for it is gone.
	disconnectGrace = 10 * time.Second
	// killLimit is how long it then has to end after KILL. A guest may pause for
	// 30 seconds and go on, so the machine isn't turned off before that.
	killLimit = 30 * time.Second
)

var (
	errScratch  = errors.New("it holds data, and the guest would format it")
	errVMEnded  = errors.New("the VM ended by itself")
	errVMFailed = errors.New("the VM failed: the guest's kernel may have crashed")
)

// attachment is the supervisor's end of the command that started it.
type attachment struct {
	gone <-chan struct{} // Closes when that command is gone, however it went.
	// turnOff ends the machine, after a save if the guest still takes one.
	turnOff func()
	// claimed goes to what happens first: the main process starts, or the
	// command that waits for it is gone.
	claimed *atomic.Bool
}

// attach watches life, a pipe that ends when the command does. discard runs if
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

// graceOp stops a workload from the server. A byte with the grace period in
// seconds follows it, and the supervisor acknowledges it before anything ends.
const graceOp byte = 'T'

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

// feeding runs the main process of a workload from the server beside the
// supervisor, in the folder that the supervisor runs in. What it returns waits a
// moment for that process's streams to end, and says what they lost.
func feeding(ctx context.Context, guest control.Backend, managed bool) func() error {
	if !managed {
		return func() error { return nil }
	}

	fed := make(chan error, 1)

	go func() { fed <- runMain(ctx, guest.Attach, ".", keptOutput) }()

	return func() error {
		select {
		case err := <-fed:
			return err
		case <-time.After(powerLimit):
			return nil
		}
	}
}

// takeGraceful reads the grace period of a stop on conn, acknowledges the stop,
// and then ends the main process and the machine.
func takeGraceful(conn net.Conn, attached attachment, stopping *halt) {
	var grace [1]byte

	_ = conn.SetReadDeadline(time.Now().Add(answerLimit))

	_, err := io.ReadFull(conn, grace[:])
	if err != nil {
		return
	}

	_, _ = conn.Write([]byte{graceOp})

	go attached.endMain(stopping, time.Duration(grace[0])*time.Second)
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
	if grace > 0 && insist(send, ended, workload.Terminate, grace) {
		return
	}

	insist(send, ended, workload.Kill, killWait)
}

// attachClient watches life for the command that waits for the main process. The
// bool says at the end whether to delete the workload's folder: always for client's
// Remove, and otherwise if the main process never started.
func attachClient(life io.Reader, client Client, stopping *halt) (attachment, *atomic.Bool) {
	discard := new(atomic.Bool)
	discard.Store(client.Remove)

	return attach(life, func() {
		discard.Store(true)
		stopping.request(true, nil)
	}, stopping.stop), discard
}

// discardLocal runs after the socket is closed.
//
//coverage:ignore Only a supervisor process cleans up an abandoned run.
func discardLocal(discard *atomic.Bool, dir, log, socket string) {
	if !discard.Load() {
		return
	}

	err := removeLocal(dir, log, socket)
	if err != nil {
		slog.Error("workload files not deleted", "folder", dir, "reason", err)
	}
}

// start reports whether the main process may start. It says so once.
func (a attachment) start() bool { return a.claimed.CompareAndSwap(false, true) }

// abandon waits for the command to go. A main process that still runs then gets
// first (HUP for a terminal, TERM otherwise), and KILL after disconnectGrace. If
// it outlives that by killLimit, its machine goes too. ended closes when the
// process has ended.
func (a attachment) abandon(first workload.Signal, send sendFunc, ended <-chan struct{}) {
	<-a.gone

	select {
	case <-ended:
		return
	default:
	}

	if insist(send, ended, first, disconnectGrace) ||
		insist(send, ended, workload.Kill, killLimit) {
		return
	}

	slog.Error("main process outlived its run command: turning the virtual machine off")
	a.turnOff()
}

// sendFunc sends the main process a signal, and reports whether the guest took it
// before the deadline.
type sendFunc func(signal workload.Signal, deadline time.Time) bool

// insist sends a signal until the guest takes it. It reports whether the process
// ends within limit, and a guest that doesn't answer can't delay that.
func insist(
	send sendFunc, ended <-chan struct{}, signal workload.Signal, limit time.Duration,
) bool {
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
// its signal after that.
func sender(guest session) sendFunc {
	return func(signal workload.Signal, deadline time.Time) bool {
		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		defer cancel()

		var params guestv1.SignalParams

		params.Container, params.Signal = new(mainName), guestv1.SignalName(signal)
		_, err := guest.Signal(ctx, params)

		return err == nil
	}
}

// finishGuest runs the signed-in guest under its own lifetime. bootErr still
// reports whether the boot was canceled before the room opened.
type finishGuest func(
	machine hypervisor.VM, guest session, exit mainExit, over, output <-chan struct{}, bootErr func() error,
) error

func (plan boot) finish(room *reception, attached attachment, stopping *halt) finishGuest {
	hasClient := plan.Client != nil

	first := workload.Terminate
	if plan.Spec.Streams.Terminal != "" {
		first = workload.Hangup
	}

	return func(
		machine hypervisor.VM, guest session, exit mainExit, over, output <-chan struct{}, bootErr func() error,
	) error {
		if hasClient {
			go attached.abandon(first, sender(guest), exit.ended)
		}

		if plan.Managed {
			end := func(grace time.Duration) { endProcess(sender(guest), exit.ended, grace) }
			stopping.main.Store(&end)
		}

		lost := feeding(context.WithoutCancel(stopping.forced), guest, plan.Managed)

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

		return errors.Join(supervise(machine, guest, stopping, pingEvery, os.Stderr), lost())
	}
}

// unasked is the error of an end that nobody asked for. A VM that ended by itself
// takes its guest's connection along, so it explains any other reason.
func unasked(why error, exit workload.VMExit) error {
	switch exit.Reason { //nolint:exhaustive // Any other end was asked for.
	case workload.VMFailed:
		why = errVMFailed
	case workload.VMStopped:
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

// connect sets up the workload's network routes before the guest starts.
func (plan boot) connect(connect Connect, config *supervisor.Config) (func(), error) {
	connect.Local(config, plan.Spec.AllowPrivate...)

	if plan.Model != nil {
		return connect.Model(plan.Spec.Labels[idLabel], *plan.Model, config)
	}

	return func() {}, nil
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

// formatsWork reports whether the first boot formats disk, a local workload's
// own copy of the workspace disk.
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

// firstBoot ends args with the script that formats disk, a local workload's own
// copy of the workspace disk, if that is marked new and the copy is blank.
// Nothing may follow it.
func (plan boot) firstBoot(args, disk string) (string, error) {
	format, err := plan.formatsWork(disk)
	if err != nil || !format {
		return args, err
	}

	return args + supervisor.FirstBoot, nil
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
