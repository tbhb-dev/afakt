// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private stop fallback.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const killSignal = "KILL"

func isMainKill(params guestv1.SignalParams) bool {
	return params.Signal == killSignal && params.Container != nil && *params.Container == mainName
}

func TestBootRecordAllowPrivate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	target := netip.MustParseAddrPort("10.0.0.5:5432")
	for _, allowed := range [][]netip.AddrPort{nil, {target}} {
		var plan boot

		plan.Spec.AllowPrivate = allowed

		err := writeBoot(dir, plan)
		if err != nil {
			t.Fatal(err)
		}

		data, err := root.ReadFile("spec")
		if err != nil || bytes.Contains(data, []byte(`"allow_private"`)) != (len(allowed) > 0) {
			t.Fatalf("allowed=%v: boot record=%s err=%v", allowed, data, err)
		}
	}
}

func TestExitShutdownWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const drain = 20 * time.Second

		tried, output := make(chan struct{}), make(chan struct{})
		close(tried)
		time.AfterFunc(drain, func() { close(output) })

		began := time.Now()

		stopAfterExit(tried, nil, output, func() {
			if took := time.Since(began); took != drain {
				t.Errorf("shutdown after %v, want %v", took, drain)
			}
		})
	})
}

// fakeSupervisor ignores SIGTERM and has a boot's records and socket.
func fakeSupervisor(t *testing.T) (*guest, *net.UnixListener, *os.Process) {
	t.Helper()

	// t.TempDir is too long for a socket address under Bazel.
	dir, err := os.MkdirTemp("/tmp", "stop") //nolint:usetesting // See above.
	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	handle := new(guest)
	handle.dir, handle.done, handle.key = dir, make(chan struct{}), make([]byte, control.KeySize)
	handle.logPath = filepath.Join(dir, "supervisor.log")

	// The test's context ends before cleanup, which kills the process.
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "trap '' TERM; echo; exec sleep 60")
	output, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())

	if output != nil {
		_, err = output.Read(make([]byte, 1)) // The trap is set.
		check(err)
	}

	go func() { _ = cmd.Wait(); handle.removeFiles(dir); close(handle.done) }() // As in reap.

	t.Cleanup(func() { <-handle.done })

	var record boot

	record.Key = handle.key
	check(writeBoot(dir, record))
	check(os.WriteFile(filepath.Join(dir, workDisk), nil, privateFile))
	check(recordProcess(dir, cmd.Process.Pid))

	address := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: unixNet}
	listener, err := net.ListenUnix(unixNet, address)
	check(err)
	t.Cleanup(func() { _ = listener.Close() })

	return handle, listener, cmd.Process
}

const silent = "silent"

// Only a silent, recorded supervisor is ended, and a shutdown always keeps the disks.
func TestStopFallback(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*guest, net.Listener) error{
		silent: func(*guest, net.Listener) error { return nil },
		"reused process ID": func(handle *guest, _ net.Listener) error {
			path := filepath.Join(handle.dir, processRecord)
			data, err := os.ReadFile(path) //nolint:gosec // The test's own directory.

			// The same process ID with another start time.
			//nolint:gosec // The test's own directory.
			return errors.Join(err, os.WriteFile(path, append(data, '1'), privateFile))
		},
		"another boot": func(handle *guest, _ net.Listener) error {
			handle.key = bytes.Repeat([]byte{1}, control.KeySize)

			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, _ := fakeSupervisor(t)
			changed := change(handle, listener)
			start := time.Now()
			err := handle.Shutdown(t.Context())

			want, ended := workload.ErrStopped, false
			if name == silent {
				want, ended = workload.ErrUnsaved, true
			}

			_, statErr := os.Stat(filepath.Join(handle.dir, workDisk))
			if changed != nil || statErr != nil || !errors.Is(err, want) ||
				handle.exited(100*time.Millisecond) != ended ||
				(handle.stops.Load() > 0) != ended || time.Since(start) > promptly {
				t.Fatalf("shutdown: %v after %v, %v, %v", err, time.Since(start), changed, statErr)
			}
		})
	}
}

// answer accepts one stop slowly, refuses any other, then saves and exits.
func answer(listener *net.UnixListener, process *os.Process, saving time.Duration) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}

	defer func() { _ = conn.Close(); _ = process.Kill() }()

	go func() {
		for other, err := listener.Accept(); err == nil; other, err = listener.Accept() {
			_ = other.Close()
		}
	}()

	var request [control.KeySize + 1]byte // The key and the operation.

	_, err = io.ReadFull(conn, request[:])
	if err != nil {
		return
	}

	for i, reply := range []byte{request[control.KeySize], savedResult} {
		time.Sleep([]time.Duration{400 * time.Millisecond, saving}[i])

		_, _ = conn.Write([]byte{reply})
	}
}

func answering(_ *guest, listener *net.UnixListener, process *os.Process) {
	go answer(listener, process, 400*time.Millisecond)
}

// The worker doesn't end a supervisor that's waiting for a save.
func saving(_ *guest, listener *net.UnixListener, process *os.Process) {
	go answer(listener, process, supervisor.SaveLimit)
}

// twoShutdowns starts a second shutdown while the first one runs.
//
//nolint:revive // Matches the method expressions beside it.
func twoShutdowns(handle *guest, ctx context.Context) error {
	first := make(chan error, 1)
	go func() { first <- handle.Shutdown(ctx) }()

	time.Sleep(200 * time.Millisecond)

	return errors.Join(handle.Shutdown(ctx), <-first)
}

// A stop outlasts its caller, and only a supervisor that's silent is signalled.
func TestStopRunsToItsEnd(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		setup func(*guest, *net.UnixListener, *os.Process)
		stop  func(*guest, context.Context) error
		want  error
		kept  bool // The disk.
	}{
		"cancelled shutdown": {nil, (*guest).Shutdown, workload.ErrUnsaved, true},
		"cancelled kill":     {nil, (*guest).Kill, nil, false},
		"slow answer":        {answering, (*guest).Shutdown, nil, true},
		"long save":          {saving, (*guest).Shutdown, nil, true},
		"two shutdowns":      {answering, twoShutdowns, nil, true},
		// The handle reaches our own child though its record names another.
		"own child": {
			func(handle *guest, _ *net.UnixListener, process *os.Process) {
				handle.child = process
				_ = os.Remove(filepath.Join(handle.dir, processRecord))
			},
			(*guest).Shutdown, workload.ErrUnsaved, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, process := fakeSupervisor(t)
			if test.setup != nil {
				test.setup(handle, listener, process)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			time.AfterFunc(100*time.Millisecond, cancel)

			err := test.stop(handle, ctx)

			_, statErr := os.Stat(filepath.Join(handle.dir, workDisk))
			if !errors.Is(err, test.want) || (statErr == nil) != test.kept ||
				!handle.exited(100*time.Millisecond) || handle.stops.Load() == 0 {
				t.Fatalf("stop: %v, disk: %v, stops %d", err, statErr, handle.stops.Load())
			}
		})
	}
}

// undeletable keeps a file in dir from being deleted until the returned function runs.
func undeletable(t *testing.T, dir string) func() {
	t.Helper()

	if os.Geteuid() == 0 {
		t.Skip("root can delete any file")
	}

	folder := filepath.Join(dir, "readonly")

	err := errors.Join(
		os.Mkdir(folder, privateDir),
		os.WriteFile(filepath.Join(folder, "file"), nil, privateFile),
	)
	//nolint:gosec // The owner has to list the folder.
	err = errors.Join(err, os.Chmod(folder, 0o500))
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // A folder needs the execute bit.
	unlock := func() { _ = os.Chmod(folder, privateDir) }
	t.Cleanup(unlock)

	return unlock
}

// checkFilesLeft fails unless err says which folder is still there, and why.
func checkFilesLeft(t *testing.T, err error, dir string) {
	t.Helper()

	_, statErr := os.Stat(dir)
	if err == nil || statErr != nil || !errors.Is(err, workload.ErrFilesLeft) ||
		!errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), dir+" is still there") {
		t.Fatalf("files left: %v, folder: %v", err, statErr)
	}
}

// A kill that can't delete the folder says so.
func TestKillReportsFilesLeft(t *testing.T) {
	t.Parallel()

	handle, listener, process := fakeSupervisor(t)
	undeletable(t, handle.dir)
	answering(handle, listener, process)

	checkFilesLeft(t, handle.Kill(t.Context()), handle.dir)
}

// The caller of `run --rm` gets the error of the cleanup after its supervisor ended.
func TestRemoveReportsFilesLeft(t *testing.T) {
	t.Parallel()

	provider, end := localFolder(t)
	dir := provider.Folder("one")

	undeletable(t, dir)
	end()

	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Exclusive)
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", ":")

	err = errors.Join(err, cmd.Start())
	if err != nil || lock == nil {
		t.Fatal(err)

		return
	}

	handle := new(guest)
	handle.dir, handle.done = dir, make(chan struct{})
	attached := handle.attach(nil, false)
	attached.g.reap(cmd, dir, lock, nil)

	checkFilesLeft(t, attached.Remove(t.Context()), dir)
}

// A workload that ended by itself keeps its disks when killed.
func TestEndedDisksStay(t *testing.T) {
	t.Parallel()

	provider, end := localFolder(t)
	dir := provider.Folder("one")

	end()

	handle := new(guest)
	handle.dir, handle.done = dir, make(chan struct{})
	close(handle.done)

	err := handle.Kill(t.Context())
	if !errors.Is(err, workload.ErrFilesLeft) {
		t.Fatalf("kill: %v, want %v", err, workload.ErrFilesLeft)
	}

	//nolint:gosec // The test's own folder.
	data, err := os.ReadFile(filepath.Join(dir, workDisk))
	if err != nil || string(data) != originalWork {
		t.Fatalf("work disk: %q, %v", data, err)
	}
}

// startLockHolder starts a stand-in worker, whose supervisor kills it and holds
// the locks until stdin closes.
func startLockHolder(
	ctx context.Context, provider Provider, lock *files.Lock,
) (io.WriteCloser, func() error, error) {
	const script = `exec 9<&0; sh -c 'kill -KILL "$1" && echo && read line' sh "$$" <&9 & wait`

	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script)

	stdin, err := cmd.StdinPipe()

	if err != nil || stdin == nil {
		return nil, nil, errors.Join(err, lock.Unlock())
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, errors.Join(err, stdin.Close(), lock.Unlock())
	}

	err = provider.startSupervisor(cmd, lock, "first")
	if err != nil {
		return nil, nil, errors.Join(err, stdin.Close(), lock.Unlock())
	}

	_, err = io.ReadFull(stdout, make([]byte, 1))
	if err != nil {
		return nil, nil, errors.Join(err, stdin.Close(), cmd.Wait(), lock.Unlock())
	}

	return stdin, cmd.Wait, nil
}

func createExclusiveLock(t *testing.T, path string) *files.Lock {
	t.Helper()

	err := atomicfile.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := files.TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		t.Fatalf("lock: %v", err)

		return nil // For the nil analyzer.
	}

	return lock
}

func assertLockHeld(t *testing.T, path string) {
	t.Helper()

	held, err := files.TryLock(path, files.Shared)
	if !errors.Is(err, files.ErrLocked) {
		if held != nil {
			_ = held.Unlock()
		}

		t.Fatalf("lock while child runs: %v, want %v", err, files.ErrLocked)
	}
}

// A supervisor holds its workload's owner lock after the process that started it
// closes its own end. go-testing-023: real child process and OS flock boundary
// require real time outside a synctest bubble; ctx bounds the child.
func TestSupervisorHoldsTheLock(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), stopLimit)
	defer cancel()

	path := filepath.Join(t.TempDir(), ownerLock)

	var provider Provider

	provider.State, provider.client = filepath.Dir(path), &Client{Remove: true, Worker: "alpha"}

	lock := createExclusiveLock(t, path)
	if lock == nil {
		return // Unreachable after createExclusiveLock.
	}

	stdin, wait, err := startLockHolder(ctx, provider, lock)
	if err != nil || stdin == nil || wait == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	t.Cleanup(func() { _ = stdin.Close(); _ = wait() })

	err = lock.Close()
	if err != nil {
		t.Fatal(err)
	}

	assertLockHeld(t, path)

	assertLockHeld(t, provider.workerLock("alpha"))

	err = stdin.Close()
	if err != nil {
		t.Fatal(err)
	}

	slot, err := files.WaitLock(ctx, provider.workerLock("alpha"), files.Exclusive)
	if err != nil || slot == nil || slot.Unlock() != nil {
		t.Fatal(err)
	}
}

// Shutdown keeps the disk of a guest that nobody manages, also after a save
// that nobody confirmed. Kill deletes it.
func TestTerminateKeepsWork(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		result byte
		end    func(app.Guest, context.Context) error
		want   error
		kept   bool
	}{
		"saved":       {'s', app.Guest.Shutdown, nil, true},
		"unconfirmed": {'u', app.Guest.Shutdown, workload.ErrUnsaved, true},
		"revoked":     {'s', app.Guest.Kill, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			const work = "a day of work"

			guest, disk := adopted(t, test.result)

			err := os.WriteFile(disk, []byte(work), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			err = test.end(guest, t.Context())
			data, _ := os.ReadFile(disk) //nolint:gosec // The test's own directory.

			if !errors.Is(err, test.want) || (string(data) == work) != test.kept {
				t.Fatalf("end: %v, disk: %q", err, data)
			}
		})
	}
}

// adopted returns the handle of a workload with a stand-in supervisor. The path is
// the workspace disk's.
//
//nolint:ireturn // The provider returns the Guest port.
func adopted(t *testing.T, result byte) (app.Guest, string) {
	t.Helper()

	// t.TempDir is too long for a socket address under Bazel.
	state, err := os.MkdirTemp("/tmp", "keep") //nolint:usetesting // See above.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(state) })

	var provider Provider

	provider.State = state
	dir := provider.Folder("one")
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	record := `{"Key":"` + key + `","Spec":{"Labels":{"afakt.workload":"one"}}}`

	err = errors.Join(
		os.Mkdir(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "spec"), []byte(record), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // The owner lock is inside the test directory.
	lock, err := os.Create(filepath.Join(dir, "owner"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = lock.Close() })

	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX)
	if err != nil {
		t.Fatal(err)
	}

	answerStop(t, dir, lock, result)

	guest, err := provider.Adopt("one")
	if err != nil {
		t.Fatal(err)
	}

	return guest, filepath.Join(dir, "work")
}

// answerStop stands in for the supervisor in dir. It accepts one stop, reports the
// result of its save, and lets go of the lock.
func answerStop(t *testing.T, dir string, lock *os.File, result byte) {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "unix", filepath.Join(dir, "control"))
	if err != nil {
		t.Fatal(err)
	}

	ended := make(chan struct{})

	t.Cleanup(func() {
		_ = listener.Close()

		<-ended // The supervisor still uses the lock, which closes next.
	})

	go func() {
		defer close(ended)

		conn, err := listener.Accept()
		if err != nil {
			return
		}

		request := make([]byte, 33) // The key and the operation.
		_, _ = io.ReadFull(conn, request)
		_, _ = conn.Write([]byte{request[32], result})
		_ = conn.Close()
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	}()
}

// managedSupervisor is fakeSupervisor for a start from the server, whose lock the
// test holds until the process has ended.
func managedSupervisor(t *testing.T) (worker.Folder, *net.UnixListener, *os.Process) {
	t.Helper()

	handle, listener, process := fakeSupervisor(t)
	handle.keep.Store(true)

	var folder worker.Folder

	folder.Dir, folder.StartID, folder.Reservation = handle.dir, aStartID, aStart().Reservation

	var writer atomicfile.Writer

	err := errors.Join(
		atomicfile.Create(filepath.Join(handle.dir, ownerLock)),
		writeRecord(writer, handle.dir, startRecord, startOfWorkload(profileOwner)),
	)
	if err != nil {
		t.Fatal(err)
	}

	release := hold(t, handle.dir)

	go func() { <-handle.done; release() }()

	return folder, listener, process
}

// takeStop acts as a supervisor that acknowledges one stop, and ends its process
// after ends. The grace period that it got goes to graces.
func takeStop(
	listener *net.UnixListener,
	process *os.Process,
	ends time.Duration,
	graces chan<- byte,
) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}

	defer func() { _ = conn.Close() }()

	var request [control.KeySize + 2]byte // The key, the operation and the grace.

	_, err = io.ReadFull(conn, request[:])
	if err != nil {
		return
	}

	_, _ = conn.Write([]byte{request[control.KeySize]})
	graces <- request[control.KeySize+1]

	time.Sleep(ends)

	_ = process.Kill()
}

// Safety and liveness: a supervisor that doesn't acknowledge a stop is ended
// within five seconds. One that does gets its whole grace period, and is ended
// only after that.
func TestStopOfStart(t *testing.T) {
	t.Parallel()

	const grace, slack = 3 * time.Second, time.Second

	for name, test := range map[string]struct {
		ends      time.Duration // Zero for a silent one.
		from, to  time.Duration
		delivered bool
	}{
		silent:              {0, 0, 5 * time.Second, false},
		"at work":           {2 * time.Second, 2 * time.Second, grace + slack, true},
		"after its promise": {time.Minute, grace + slack, grace + slack + 2*time.Second, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			took, graces := stopStandIn(t, test.ends, grace, slack)

			if took < test.from || took > test.to || test.delivered != (len(graces) == 1) {
				t.Fatalf("stopped after %v", took)
			}

			if test.delivered && <-graces != 3 {
				t.Error("the grace period didn't arrive")
			}
		})
	}
}

// stopStandIn stops the start of a stand-in supervisor, which acknowledges and
// ends after ends, or stays silent for zero. The machine has to be gone then.
func stopStandIn(t *testing.T, ends, grace, slack time.Duration) (time.Duration, chan byte) {
	t.Helper()

	folder, listener, process := managedSupervisor(t)
	graces := make(chan byte, 1)

	if ends > 0 {
		go takeStop(listener, process, ends, graces)
	}

	var provider Provider

	provider.slack = slack
	began := time.Now()
	err := provider.Stop(t.Context(), folder, grace)
	took := time.Since(began)
	held, heldErr := isHeld(folder.Dir)

	if err != nil || heldErr != nil || held {
		t.Fatalf("stop: %v, %v, held %t, after %v", err, heldErr, held, took)
	}

	return took, graces
}

// Safety: a folder that another reservation has taken stops nothing, and the
// first reason to end a start stays.
func TestCause(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	old := onlyStart(t, provider)
	old.Reservation++

	stopped := worker.Cause{
		Reason: worker.StoppedReason,
		At:     time.Unix(10, 0).UTC(),
		Grace:  time.Second,
	}
	later := worker.Cause{Reason: worker.DeadlineReason, At: time.Unix(20, 0).UTC(), Grace: 0}

	if !errors.Is(provider.Cause(old, stopped), errOtherStart) ||
		!errors.Is(provider.Stop(t.Context(), old, 0), errOtherStart) {
		t.Error("another reservation got through")
	}

	start := onlyStart(t, provider)
	err := errors.Join(provider.Cause(start, stopped), provider.Cause(start, later),
		provider.Stop(t.Context(), start, 0))
	got := onlyStart(t, provider).Cause

	if err != nil || got == nil || *got != stopped {
		t.Errorf("%v: %+v in %s", err, got, dir)
	}
}

// Safety: no supervisor ends on a stop of the other kind of workload.
func TestOtherKind(t *testing.T) {
	t.Parallel()

	for opcode, ofManaged := range map[byte]bool{'K': false, 'S': false, graceOp: true} {
		if otherKind(opcode, ofManaged) || !otherKind(opcode, !ofManaged) {
			t.Errorf("%c isn't only for managed = %t", opcode, ofManaged)
		}
	}

	if otherKind(control.CommandOp, true) || otherKind(control.CommandOp, false) {
		t.Error("a command is for both kinds")
	}
}
