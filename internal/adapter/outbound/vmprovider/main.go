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
	clientLifeFD = 4           // The first file after the owner lock.
	followDelay  = time.Second // Between two tries of a signal or of a record.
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

		return supervise(machine, guest, stopping, pingEvery, os.Stderr)
	}
}

// mainExit passes on how the main process ended.
type mainExit struct {
	ended chan struct{} // Closes when it has.
	code  chan int
	tried chan struct{} // Closes after the first attempt to record the exit.
}

func newMainExit() mainExit {
	return mainExit{ended: make(chan struct{}), code: make(chan int, 1), tried: make(chan struct{})}
}

// recordMain runs session, and records in dir how the main process ended meanwhile. If
// it can't, the error has [errUnrecorded] too.
func recordMain(dir string, session func(exit mainExit, over <-chan struct{}) error) error {
	exit, over, kept := newMainExit(), make(chan struct{}), make(chan error, 1)

	go func() { kept <- exit.keep(over, dir) }()

	err := session(exit, over)

	close(over) // After the guest's last report.

	return errors.Join(err, <-kept)
}

// report takes the exit code, once, and never waits.
func (m mainExit) report(code int) {
	m.code <- code

	close(m.ended)
}

// keep records the exit code in dir. over closes when no report can come anymore,
// and one that has come by then still counts. The error is [errUnrecorded].
func (m mainExit) keep(over <-chan struct{}, dir string) error {
	select {
	case <-m.ended:
	case <-over:
	}

	select {
	case code := <-m.code:
		return keepExit(over, dir, code, m.tried)
	default:
		return nil
	}
}

// keepExit records the main process's status in dir. If that fails, such as on a
// full disk, it retries through shutdown, with one last try once over closes.
func keepExit(over <-chan struct{}, dir string, status int, tried chan<- struct{}) error {
	// ast-grep-ignore: fault-handling-003 -- Retries the exit record while running, with one last try at shutdown.
	for logged, last := false, false; ; logged = true {
		err := recordExit(dir, status)

		if !logged {
			close(tried)
		}

		if err == nil {
			return nil
		}

		if last {
			return fmt.Errorf("%w: %w", errUnrecorded, err)
		}

		if !logged { // The log is on the same disk.
			slog.Error("exit status not recorded yet", "reason", err)
		}

		select {
		case <-over:
			last = true
		case <-time.After(followDelay):
		}
	}
}

func recordExit(dir string, status int) error {
	path := filepath.Join(dir, exitedRecord)

	err := os.WriteFile(path+".new", []byte(strconv.Itoa(status)), privateFile)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(os.Rename(path+".new", path))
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
	if !plan.Managed && plan.Spec.Egress == "" {
		connect.Local(config, plan.Spec.AllowPrivate...)
	}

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

	if err != nil || !plan.Managed {
		return plan, err
	}

	// From here on machine setup may create the only copy of a managed disk.
	return plan, errors.Join(os.WriteFile("managed", nil, privateFile))
}

// formatsWork reports whether the first boot formats disk, a local workload's
// own copy of the workspace disk.
func (plan boot) formatsWork(disk string) (bool, error) {
	if plan.Managed || plan.Spec.Workspace != nil {
		return false, nil
	}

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

// packArgument names the packs of kernel modules that the workload needs. The
// guest loads no other pack, and none later.
func packArgument(resources workload.Resources) string {
	if resources.Docker {
		return " afakt.packs=docker"
	}

	return " afakt.packs=none"
}
