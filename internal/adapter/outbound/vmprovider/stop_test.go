// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private stop fallback.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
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
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const (
	killSignal     = "KILL"
	testWorkloadID = "workload"
)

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

// fakeSupervisor ignores SIGTERM and has a managed boot's records and socket.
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
	handle.owner = workload.Owner{WorkloadID: testWorkloadID, Generation: 1}

	// The test's context ends before cleanup, which kills the process.
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "trap '' TERM; echo; exec sleep 60")
	output, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())

	if output != nil {
		_, err = output.Read(make([]byte, 1)) // The trap is set.
		check(err)
	}

	go func() { _ = cmd.Wait(); close(handle.done) }()

	t.Cleanup(func() { <-handle.done })

	var record boot

	record.Key = handle.key
	check(writeBoot(dir, record))
	check(os.WriteFile(filepath.Join(dir, workDisk), nil, privateFile))
	check(writeFence(filepath.Join(dir, fenceRecord), handle.owner))
	check(recordProcess(dir, cmd.Process.Pid))

	address := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: unixNet}
	listener, err := net.ListenUnix(unixNet, address)
	check(err)
	t.Cleanup(func() { _ = listener.Close() })

	return handle, listener, cmd.Process
}

// Only a silent, recorded supervisor is ended, and managed disks always stay.
func TestStopFallback(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*guest, net.Listener) error{
		"silent": func(*guest, net.Listener) error { return nil },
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
		"newer owner": func(handle *guest, _ net.Listener) error {
			newer := handle.owner
			newer.Generation++

			return writeFence(filepath.Join(handle.dir, fenceRecord), newer)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, _ := fakeSupervisor(t)
			changed := change(handle, listener)
			start := time.Now()
			err := handle.Shutdown(t.Context())

			want, ended := workload.ErrStopped, false
			if name == "silent" {
				want, ended = workload.ErrUnsaved, true
			}

			_, statErr := os.Stat(filepath.Join(handle.dir, workDisk))
			if changed != nil || statErr != nil || !errors.Is(err, want) ||
				handle.exited(100*time.Millisecond) != ended ||
				(handle.stops.Load() > 0) != ended || time.Since(start) > 3*time.Second {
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

	var (
		request [control.KeySize + 2]byte // The key, 'F' and the operation.
		owner   workload.Owner
	)

	_, err = io.ReadFull(conn, request[:])
	if err != nil || json.NewDecoder(conn).Decode(&owner) != nil {
		return
	}

	for i, reply := range []byte{request[control.KeySize+1], savedResult} {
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
		kept  bool // The managed disk.
	}{
		"cancelled shutdown": {nil, (*guest).Shutdown, workload.ErrUnsaved, true},
		"cancelled kill":     {nil, (*guest).Kill, nil, false},
		"unmanaged": {
			func(handle *guest, _ *net.UnixListener, _ *os.Process) { handle.owner.Generation = 0 },
			(*guest).Shutdown, workload.ErrUnsaved, true,
		},
		"slow answer":   {answering, (*guest).Shutdown, nil, true},
		"long save":     {saving, (*guest).Shutdown, nil, true},
		"two shutdowns": {answering, twoShutdowns, nil, true},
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

// A kill that can't delete the folder of a worker's workload says so.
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

	lock, err := host.New().TryLock(filepath.Join(dir, ownerLock), files.Exclusive)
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

// A managed workload that ended by itself keeps its disks when discarded or killed.
func TestManagedDisksStay(t *testing.T) {
	t.Parallel()

	for name, action := range map[string]func(*testing.T, Provider, string, workload.Owner){
		"discard": func(t *testing.T, provider Provider, _ string, owner workload.Owner) {
			t.Helper()

			var spec workload.WorkloadSpec

			spec.Owner = owner

			err := provider.Discard(t.Context(), spec)
			if err != nil {
				t.Fatalf("discard: %v", err)
			}
		},
		"kill": func(t *testing.T, _ Provider, dir string, owner workload.Owner) {
			t.Helper()

			handle := new(guest)
			handle.dir, handle.owner, handle.done = dir, owner, make(chan struct{})
			close(handle.done)

			err := handle.Kill(t.Context())
			if !errors.Is(err, workload.ErrFilesLeft) {
				t.Fatalf("kill: %v, want %v", err, workload.ErrFilesLeft)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, end := localFolder(t)
			dir := provider.Folder("one")

			end()

			record, err := readBoot(dir)
			record.Managed = true

			err = errors.Join(err, writeBoot(dir, record))
			if err != nil {
				t.Fatal(err)
			}

			owner := workload.Owner{WorkloadID: record.Spec.Labels[idLabel], Generation: 1}
			action(t, provider, dir, owner)

			const workspaceData = "data"

			//nolint:gosec // The test's own folder.
			data, err := os.ReadFile(filepath.Join(dir, workDisk))
			if err != nil || string(data) != workspaceData {
				t.Fatalf("work disk: %q, %v", data, err)
			}
		})
	}
}

// startLockHolder starts a stand-in worker, whose supervisor kills it and holds
// the locks until stdin closes.
func startLockHolder(
	ctx context.Context, provider Provider, lock files.Lock,
) (io.WriteCloser, func() error, error) {
	const script = `exec 9<&0; sh -c 'kill -KILL "$1" && echo && read line' sh "$$" <&9 & wait`

	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script)

	stdin, err := cmd.StdinPipe()

	err = errors.Join(err, atomicfile.Create(provider.workerLock("alpha")))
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

//nolint:ireturn // As the driver.
func createExclusiveLock(t *testing.T, path string) files.Lock {
	t.Helper()

	err := atomicfile.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := host.New().TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		t.Fatalf("lock: %v", err)

		return nil // For the nil analyzer.
	}

	return lock
}

func assertLockHeld(t *testing.T, path string) {
	t.Helper()

	held, err := host.New().TryLock(path, files.Shared)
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

	provider.State, provider.client = filepath.Dir(path), new(AgentClient("alpha"))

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

	err = errors.Join(stdin.Close(), provider.WaitWorker(ctx, func(string, ...any) {}, "alpha"))
	if err != nil {
		t.Fatal(err)
	}
}

// Shutdown keeps the disk of a guest that nobody manages, also after a save
// that nobody confirmed. Kill deletes it.
func TestTerminateKeepsWork(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		result byte
		end    func(port.Guest, context.Context) error
		want   error
		kept   bool
	}{
		"saved":       {'s', port.Guest.Shutdown, nil, true},
		"unconfirmed": {'u', port.Guest.Shutdown, workload.ErrUnsaved, true},
		"revoked":     {'s', port.Guest.Kill, nil, false},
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
func adopted(t *testing.T, result byte) (port.Guest, string) {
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
