// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	workDisk    = "work"
	baseDisk    = "base"
	doneFrame   = "done"
	retryDelay  = 20 * time.Millisecond
	launchLimit = 90 * time.Second
	stopLimit   = 4 * time.Second
)

var _ error = syscall.Errno(0)

// Provider keeps one private control socket per workload generation.
type Provider struct {
	Binary, Assets, State string
}
type guest struct {
	owner    workload.Owner
	stops    atomic.Int32 // Stops in progress, or that ended the guest.
	mu       sync.Mutex
	shutdown func() error // The shutdown in progress.
	child    *os.Process  // Set only for a supervisor this worker started.
	dir      string
	key      []byte
	done     chan struct{}
	dialed   func() // Set only by tests, to delay a request.
}

// Launch adopts a matching live supervisor or boots a new guest. When it fails,
// it ends only a supervisor that it started.
//
//nolint:ireturn // VMProvider returns the Guest port.
func (p Provider) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	if spec.Egress == workload.EgressOpen {
		return nil, fmt.Errorf("open egress on macOS: %w", workload.ErrUnsupported)
	}

	err := os.MkdirAll(p.State, privateDir)
	if err != nil {
		return nil, errors.Join(err)
	}

	workloadID, err := workloadIDFor(spec)
	if err != nil {
		return nil, err
	}

	dir := p.Folder(workloadID)

	handle := new(guest)
	handle.dir = dir
	handle.owner = spec.Owner
	handle.done = make(chan struct{})

	err = os.Mkdir(dir, privateDir)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return nil, errors.Join(err)
	}

	err = p.start(ctx, handle, spec)
	if err != nil {
		return nil, err
	}

	err = handle.ready(ctx)
	if err != nil {
		return nil, err
	}

	if handle.owner.Generation != 0 {
		err = handle.authorize(ctx, 'B')
		if err != nil {
			return nil, err
		}
	}

	return handle, nil
}

// Attach adopts the supervisor of a running workload. It asks the guest nothing
// and never ends it, so it also reaches a guest that doesn't answer.
//
//nolint:ireturn // Callers use the Guest port.
func (p Provider) Attach(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	workloadID, err := workloadIDFor(spec)
	if err != nil {
		return nil, err
	}

	handle := new(guest)
	handle.dir = p.Folder(workloadID)
	handle.owner = spec.Owner
	handle.done = make(chan struct{})

	live, err := liveSupervisor(handle.dir)
	if !live {
		return nil, errors.Join(workload.ErrStopped, err)
	}

	err = p.start(ctx, handle, spec)
	if err != nil {
		return nil, err
	}

	return handle, nil
}

// Adopted reports that the supervisor was running before this handle reached it.
func (handle *guest) Adopted() bool { return handle.child == nil }

// abandon ends the guest of a failed launch, unless its supervisor was adopted.
func (handle *guest) abandon(ctx context.Context) {
	if !handle.Adopted() {
		_ = handle.Kill(context.WithoutCancel(ctx))
	}
}

func workloadIDFor(spec workload.WorkloadSpec) (string, error) {
	workloadID := spec.Labels["afakt.workload"]
	if spec.Owner.Generation != 0 && (workloadID == "" || spec.Owner.WorkloadID != workloadID) {
		return "", workload.ErrStopped
	}

	if workloadID == "" {
		workloadID = randomID()
	}

	return workloadID, nil
}

// Running reads the boot records held by live supervisors after a worker restart.
// It marks each folder whose supervisor is gone as lost.
func (p Provider) Running() ([]workload.WorkloadSpec, []Stranded, error) {
	return p.running(false)
}

// RunningUnmanaged discovers only supervisors launched without worker ownership.
func (p Provider) RunningUnmanaged() ([]workload.WorkloadSpec, error) {
	specs, _, err := p.running(true)

	return specs, err
}

// running fails only when it can't read the state folder, not a workload's.
func (p Provider) running(unmanagedOnly bool) ([]workload.WorkloadSpec, []Stranded, error) {
	entries, err := os.ReadDir(p.State)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.Join(err)
	}

	var specs []workload.WorkloadSpec

	var stranded []Stranded

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		record, left := inspect(filepath.Join(p.State, entry.Name()))
		if left != nil {
			if unmanagedOnly { // Local IDs are never reused, so nothing is marked.
				slog.Warn("local workload folder kept", "folder", left.Dir, "reason", left.Reason)
			} else {
				left.mark()
			}

			stranded = append(stranded, *left)
		}

		if record != nil && (!unmanagedOnly || !record.Managed) {
			specs = append(specs, record.Spec)
		}
	}

	return specs, stranded, nil
}

func liveSupervisor(dir string) (bool, error) {
	//nolint:gosec // The owner lock lives beside its launch record.
	lock, err := os.Open(filepath.Join(dir, "owner"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, errors.Join(err)
	}

	defer func() { _ = lock.Close() }()

	err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return true, nil
	}

	if err != nil {
		return false, errors.Join(err)
	}

	// The owner lock proves no running guest still uses this base.
	err = os.RemoveAll(filepath.Join(dir, bootDir))
	if err != nil {
		return false, errors.Join(err)
	}

	// A managed disk may be the only copy. So may one with an unreadable record.
	record, recordErr := readBoot(dir)

	_, err = os.Lstat(filepath.Join(dir, "managed"))
	if recordErr != nil || record.Managed || !errors.Is(err, os.ErrNotExist) {
		return false, workload.ErrStopped
	}
	// Keep the exclusive lock until the abandoned disks are gone.
	return false, errors.Join(os.RemoveAll(dir))
}

func (handle *guest) Done() <-chan struct{} { return handle.done }

// Shutdown joins a shutdown that's already running and returns its result.
func (handle *guest) Shutdown(ctx context.Context) error {
	handle.mu.Lock()

	run := handle.shutdown
	if run == nil {
		run = sync.OnceValue(func() error {
			defer func() {
				handle.mu.Lock()
				defer handle.mu.Unlock()

				handle.shutdown = nil
			}()

			return handle.stop(ctx, 'S')
		})
		handle.shutdown = run
	}

	handle.mu.Unlock()

	return run()
}

// Kill forces the guest to stop, even while a shutdown is running.
func (handle *guest) Kill(ctx context.Context) error { return handle.stop(ctx, 'K') }

func (handle *guest) ready(ctx context.Context) error {
	timeout := time.NewTimer(launchLimit)
	defer timeout.Stop()

	for {
		if handle.Health(ctx) == nil {
			return nil
		}

		select {
		case <-handle.done:
			return workload.ErrStopped
		case <-ctx.Done():
			handle.abandon(ctx)

			return errors.Join(ctx.Err())
		case <-timeout.C:
			handle.abandon(ctx)

			return context.DeadlineExceeded
		case <-time.After(retryDelay):
		}
	}
}

func (handle *guest) connect(ctx context.Context, operation byte) (net.Conn, error) {
	if len(handle.key) != keySize {
		return nil, workload.ErrStopped
	}

	select {
	case <-handle.done:
		return nil, workload.ErrStopped
	default:
	}

	conn, err := new(net.Dialer).DialContext(ctx, "unix", filepath.Join(handle.dir, "control"))
	if err != nil {
		// Only a free owner lock, which closes done, means gone. A live
		// supervisor that doesn't listen is silent.
		return nil, errors.Join(workload.ErrStopped, errUnheard)
	}

	if handle.dialed != nil {
		handle.dialed()
	}

	request := make([]byte, keySize+1)
	copy(request, handle.key)
	request[keySize] = operation

	_, err = conn.Write(request)
	if err != nil {
		_ = conn.Close()

		// The supervisor closed or reset the connection, which refuses the request.
		return nil, errors.Join(errRefused, err)
	}

	return conn, nil
}

// authorize uses only the private host socket. A rejected or unanswered
// request must never fall back to a signal against a managed supervisor.
func (handle *guest) authorize(ctx context.Context, operation byte) error {
	conn, err := handle.ask(ctx, operation, stopLimit)
	if err != nil {
		if ctx.Err() != nil { // A cancelled launch still ends the guest it started.
			handle.abandon(ctx)
		}

		return workload.ErrStopped
	}

	return errors.Join(conn.Close())
}

// ask sends one operation. The supervisor has until limit to accept it.
func (handle *guest) ask(ctx context.Context, kind byte, limit time.Duration) (net.Conn, error) {
	opcode := kind
	if handle.owner.Generation != 0 {
		opcode = 'F'
	}

	conn, err := handle.connect(ctx, opcode)
	if err != nil {
		return nil, err
	}

	_ = conn.SetDeadline(time.Now().Add(limit))

	if handle.owner.Generation != 0 {
		_, err = conn.Write([]byte{kind})
		if err == nil {
			err = json.NewEncoder(conn).Encode(handle.owner)
		}
	}

	var ack [1]byte
	if err == nil {
		_, err = io.ReadFull(conn, ack[:])
	}

	if !errors.Is(err, os.ErrDeadlineExceeded) && (err != nil || ack[0] != kind) {
		err = errRefused
	}

	if err != nil {
		_ = conn.Close()

		return nil, err
	}

	return conn, nil
}

// stop ends the guest. An unconfirmed shutdown is [workload.ErrUnsaved] and keeps disks.
// Once begun it runs to its end, whatever the caller does: every wait has a limit.
func (handle *guest) stop(ctx context.Context, operation byte) error {
	select {
	case <-handle.done:
		return nil
	default:
	}

	handle.stops.Add(1)

	defer func() {
		if !handle.exited(0) {
			handle.stops.Add(-1)
		}
	}()

	var result [1]byte

	own, cancel := context.WithTimeout(context.WithoutCancel(ctx), answerLimit)
	defer cancel()

	conn, err := handle.askStop(own, operation)
	if err == nil {
		defer func() { _ = conn.Close() }()

		if operation == 'S' {
			_ = conn.SetDeadline(time.Now().Add(stopLimit))
			_, _ = io.ReadFull(conn, result[:])
		}
	}

	err = handle.await(err)

	switch {
	case err != nil:
		return err
	case operation == 'S' && result[0] != savedResult:
		return workload.ErrUnsaved
	case handle.owner.Generation != 0:
		return errors.Join(os.RemoveAll(handle.dir))
	}

	return nil
}

// askStop redials until ctx ends, because a queue can be full for a moment.
func (handle *guest) askStop(ctx context.Context, operation byte) (net.Conn, error) {
	for {
		conn, err := handle.ask(ctx, operation, answerLimit)
		if !errors.Is(err, errUnheard) || ctx.Err() != nil || handle.exited(retryDelay) {
			return conn, err
		}
	}
}

// await waits for the guest to end, and ends a supervisor that's silent or slow.
// It never signals one that refused.
func (handle *guest) await(asked error) error {
	switch {
	case asked == nil && handle.exited(stopLimit):
		return nil
	case asked == nil || errors.Is(asked, os.ErrDeadlineExceeded):
		return handle.end()
	case handle.exited(answerLimit):
		return nil
	}

	return workload.ErrStopped
}

func (p Provider) start(ctx context.Context, handle *guest, spec workload.WorkloadSpec) error {
	dir := handle.dir
	//nolint:gosec // Directory names are hashes under the operator state root.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	defer func() {
		if lock != nil {
			_ = lock.Close()
		}
	}()

	plan := boot{Managed: spec.Owner.Generation != 0, Assets: p.Assets, Spec: spec, Key: nil}

	err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	switch {
	case errors.Is(err, unix.EWOULDBLOCK):
		err = handle.adoptKey(dir, plan)
		if err != nil {
			return err
		}

		go handle.monitor(dir, lock)
		// Keep the monitor descriptor alive after Launch.
		lock = nil
	case err != nil:
		return errors.Join(err)
	default:
		plan.Key = make([]byte, keySize)

		_, err = rand.Read(plan.Key)
		if err != nil {
			return errors.Join(err)
		}

		handle.key = plan.Key

		err = p.spawn(ctx, handle, lock, plan)
		if err != nil {
			return err
		}
		// The waiter shares the inherited lock until it removes boot assets.
		lock = nil
	}

	return nil
}

// release removes the boot assets, and the whole directory for generation zero.
func (handle *guest) release(dir string) {
	if handle.owner.Generation != 0 {
		_ = os.Remove(filepath.Join(dir, "control")) // A killed supervisor leaves it.
		dir = filepath.Join(dir, bootDir)
	}

	_ = os.RemoveAll(dir)
}

// monitor waits for the adopted supervisor to drop its owner lock.
func (handle *guest) monitor(dir string, lock *os.File) {
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX) == nil {
		handle.release(dir)
	}

	close(handle.done)

	_ = lock.Close()
}

// reap waits for the spawned supervisor and removes its boot assets.
func (handle *guest) reap(cmd *exec.Cmd, dir string, lock *os.File) {
	_ = cmd.Wait()

	handle.release(dir)

	_ = lock.Close()

	close(handle.done)
}

func (handle *guest) adoptKey(dir string, plan boot) error {
	//nolint:gosec // Same private directory as the owner lock.
	existing, err := os.ReadFile(filepath.Join(dir, "spec"))

	var record boot

	//nolint:musttag // Private supervisor schema uses shared workload types.
	if err != nil || json.Unmarshal(existing, &record) != nil || len(record.Key) != keySize {
		return os.ErrExist
	}

	plan.Key = record.Key
	//nolint:musttag // Private supervisor schema uses shared workload types.
	spec, err := json.Marshal(plan)
	if err != nil || !bytes.Equal(existing, spec) {
		return os.ErrExist
	}

	handle.key = plan.Key

	return nil
}

func (p Provider) spawn(ctx context.Context, handle *guest, lock *os.File, plan boot) error {
	dir := handle.dir

	err := refuseLost(dir)
	if err != nil {
		return err
	}

	err = os.RemoveAll(filepath.Join(dir, bootDir))
	if err != nil {
		return errors.Join(err)
	}

	err = handle.stageBoot(ctx, dir, plan)
	if err != nil {
		return err
	}

	//nolint:gosec // Operator-selected sibling executable.
	cmd := exec.CommandContext(
		context.WithoutCancel(ctx),
		p.Binary,
	)
	cmd.Dir, cmd.Env = dir, supervisorEnv()
	// Pass an inherited file. A pipe writer dies with the worker at Start.
	//nolint:gosec // Private boot record just written under the owner lock.
	spec, err := os.Open(filepath.Join(dir, "spec"))
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = spec.Close() }()

	cmd.Stdin = spec
	cmd.Stderr = os.Stderr
	cmd.ExtraFiles = []*os.File{lock}

	if handle.owner.Generation == 0 {
		output, err := handle.openSupervisorLog()
		if err != nil {
			return err
		}
		defer func() { _ = output.Close() }()

		cmd.Stdout, cmd.Stderr = output, output
	}

	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Setsid = true

	err = cmd.Start()
	if err != nil {
		_ = os.RemoveAll(dir)

		return errors.Join(err)
	}

	handle.child = cmd.Process
	go handle.reap(cmd, dir, lock)

	return nil
}

// reset removes a previous boot's files and names a managed guest's first
// owner.
func (handle *guest) reset(dir string) error {
	for _, name := range []string{workDisk, "scratch", "control", "pid", processRecord} {
		_ = os.Remove(filepath.Join(dir, name))
	}

	if handle.owner.Generation == 0 {
		return nil
	}

	return writeFence(filepath.Join(dir, fenceRecord), handle.owner)
}

// stageBoot replaces the last boot's records and fetches the images for a new supervisor.
func (handle *guest) stageBoot(ctx context.Context, dir string, plan boot) error {
	err := handle.reset(dir)
	// The record precedes the fetch: the owner lock already reads as live.
	if err == nil {
		err = writeBoot(dir, plan)
	}

	if err != nil {
		return errors.Join(err)
	}

	err = provision(ctx, dir, plan)
	if err != nil {
		handle.release(dir)
	}

	return err
}

func writeBoot(dir string, plan boot) error {
	file, err := os.CreateTemp(dir, "spec-*")
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = file.Close(); _ = os.Remove(file.Name()) }()

	//nolint:musttag // Private supervisor schema uses shared workload types.
	data, err := json.Marshal(plan)
	if err != nil {
		return errors.Join(err)
	}

	_, err = file.Write(data)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(os.Rename(file.Name(), filepath.Join(dir, "spec")))
}

// A local supervisor outlives the invoking CLI and its output pipes.
func (handle *guest) openSupervisorLog() (*os.File, error) {
	path := filepath.Join(handle.dir, "supervisor.log")
	//nolint:gosec // The log belongs to the private workload directory.
	output, err := os.OpenFile(
		path,
		os.O_CREATE|os.O_WRONLY|os.O_APPEND|unix.O_NOFOLLOW,
		privateFile,
	)

	return output, errors.Join(err)
}
