// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/process"
)

const (
	workDisk    = "work"
	baseDisk    = "base"
	retryDelay  = 20 * time.Millisecond
	launchLimit = 90 * time.Second
	stopLimit   = 4 * time.Second
	workerWait  = 2 * time.Minute
	bootLog     = 1 << 20 // More than a supervisor logs until the container runs.
	reasonLog   = 1 << 16 // The end of a log, which has the reason for the end.
	// Release this lock with Unlock. A close alone leaves it held while a process
	// that was forked meanwhile still has the file.
	ownerLock = "owner"
)

var (
	// errEnded comes before the reason in a supervisor's log, if the workload ended
	// without being asked to.
	errEnded    = errors.New("the workload ended")
	errVMEnded  = errors.New("the VM ended by itself")
	errVMFailed = errors.New("the VM failed: the guest's kernel may have crashed")
)

// Provider keeps one private control socket per workload generation.
type Provider struct {
	Binary, Assets, State string
	Cache, Logs, Sockets  string

	// Progress gets the progress of image fetches, for a person. Nil keeps quiet.
	Progress io.Writer
	// Telemetry records the calls of image fetches. Nil records nothing.
	Telemetry *faults.Telemetry //exhaustruct:optional
	images    source            // Set only by tests.

	//exhaustruct:optional
	Link string // The server's link.sock, for a workload with a profile.
	//exhaustruct:optional
	Profile string // The LLM profile of a new workload. Empty means none.
	//exhaustruct:optional
	Worker string // A named agent worker reserves its slot until the supervisor exits.

	//exhaustruct:optional
	client *Client // Set for a command that waits for the main process.
	//exhaustruct:optional
	life *os.File // That command's pipe, which the supervisor reads.
	//exhaustruct:optional
	launch time.Duration // Set only by tests, in place of launchLimit.
}
type guest struct {
	owner    workload.Owner
	stops    atomic.Int32 // Stops in progress, or that ended the guest.
	kills    atomic.Int32 // Kills in progress, or that ended the guest.
	mu       sync.Mutex
	shutdown func() error // The shutdown in progress.
	child    *os.Process  // Set only for a supervisor this worker started.
	dir      string
	logPath  string
	socket   string
	key      []byte
	done     chan struct{}
	failure  error  // Why the workload ended, if the log says so. Set before done closes.
	log      []byte // What our own supervisor logged, once done is closed.
	// Where that goes if the start fails.
	failedLog string
	dialed    func()      // Set only by tests, to delay a request.
	keep      atomic.Bool // Only a kill deletes the folder of an unmanaged guest.
	left      error       // Why files stayed. Set before done closes.
}

// Launch adopts a matching live supervisor or boots a new guest.
//
//nolint:ireturn // VMProvider returns the Guest port.
func (p Provider) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	if spec.Egress == workload.EgressOpen {
		return nil, fmt.Errorf("open egress on a local workload: %w", workload.ErrUnsupported)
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
	handle.logPath, handle.failedLog = p.supervisorLog(dir), p.failedLog(dir)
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

	err = handle.ready(ctx, cmp.Or(p.launch, launchLimit))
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

// WaitWorker waits for a previous supervisor before this worker polls Temporal.
func (p Provider) WaitWorker(ctx context.Context, log *slog.Logger) error {
	path := p.workerLock()

	workloadID, err := fs.ReadFile(os.DirFS(p.State), filepath.Base(path))
	if errors.Is(err, os.ErrNotExist) {
		return errors.Join(os.MkdirAll(p.State, privateDir), files.Create(path))
	}

	log.InfoContext(ctx, "checking the previous agent workload", "workload", string(workloadID))

	wait, cancel := context.WithTimeout(ctx, workerWait)
	defer cancel()

	lock, err := host.New().WaitLock(wait, path, files.Exclusive)
	if err != nil {
		return fmt.Errorf("clear slot with 'afakt workload delete --local %s': %w", workloadID, err)
	}

	return errors.Join(lock.Unlock())
}

// Running reads the boot records held by live supervisors after a worker restart.
// It marks each folder whose supervisor is gone as lost. It fails only when it
// can't read the state folder, not a workload's.
func (p Provider) Running() ([]workload.WorkloadSpec, []Stranded, error) {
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
			left.mark()

			stranded = append(stranded, *left)
		}

		if record != nil {
			specs = append(specs, record.Spec)
		}
	}

	return specs, stranded, nil
}

func (p Provider) workerLock() string { return filepath.Join(p.State, ".worker-"+p.Worker) }

func (p Provider) controlSocket(dir string) string {
	if p.Sockets != "" {
		return filepath.Join(p.Sockets, filepath.Base(dir), "control")
	}

	return ""
}

func (p Provider) supervisorLog(dir string) string {
	if p.Logs == "" {
		return filepath.Join(dir, "supervisor.log")
	}

	return filepath.Join(p.Logs, filepath.Base(dir)+".log")
}

func liveSupervisor(dir string) (bool, error) {
	lock, err := host.New().TryLock(filepath.Join(dir, ownerLock), files.Exclusive)
	if err != nil {
		live := errors.Is(err, files.ErrLocked)
		if live || errors.Is(err, os.ErrNotExist) {
			err = nil
		}

		return live, errors.Join(err)
	}

	defer func() { _ = lock.Unlock() }()

	// The owner lock proves no running guest still uses this base.
	err = discardBoot(dir)
	if err != nil {
		return false, err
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

// Shutdown keeps the guest's folder, so only a caller that needs nothing in it
// may delete it. It joins a shutdown that's already running.
func (handle *guest) Shutdown(ctx context.Context) error {
	handle.keep.Store(true)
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

// Kill forces the guest to stop, even while a shutdown is running, and deletes
// its folder. It returns [workload.ErrFilesLeft] if the folder is still there.
func (handle *guest) Kill(ctx context.Context) error {
	ended := handle.exited(0)

	handle.kills.Add(1)

	err := handle.stop(ctx, 'K')
	if err != nil {
		handle.kills.Add(-1)

		return err
	}

	// The disks of a managed guest that ended by itself may be the only copy.
	if handle.owner.Generation != 0 && !ended {
		return handle.filesLeft(os.RemoveAll(handle.dir))
	}

	return handle.filesLeft(handle.left)
}

func (handle *guest) ready(ctx context.Context, limit time.Duration) error {
	timeout := time.NewTimer(limit)
	defer timeout.Stop()

	for {
		if handle.Health(ctx) == nil {
			return nil
		}

		select {
		case <-handle.done:
			return handle.failed(workload.ErrStopped)
		case <-ctx.Done():
			_ = handle.Kill(context.WithoutCancel(ctx))

			return errors.Join(ctx.Err())
		case <-timeout.C:
			_ = handle.Kill(context.WithoutCancel(ctx))

			if handle.exited(0) {
				return handle.failed(context.DeadlineExceeded)
			}

			return context.DeadlineExceeded
		case <-time.After(retryDelay):
		}
	}
}

//nolint:forbidigo // A local socket. ctx ends the dial and control.Call, and ask has a limit. The first write has none.
func (handle *guest) connect(ctx context.Context, operation byte) (net.Conn, error) {
	if len(handle.key) != control.KeySize {
		return nil, workload.ErrStopped
	}

	select {
	case <-handle.done:
		return nil, workload.ErrStopped
	default:
	}

	path := cmp.Or(handle.socket, filepath.Join(handle.dir, "control"))

	conn, err := new(net.Dialer).DialContext(ctx, unixNet, path)
	if err != nil {
		// Only a free owner lock, which closes done, means gone. A live
		// supervisor that doesn't listen is silent.
		return nil, errors.Join(workload.ErrStopped, errUnheard)
	}

	if handle.dialed != nil {
		handle.dialed()
	}

	request := make([]byte, control.KeySize+1)
	copy(request, handle.key)
	request[control.KeySize] = operation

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
		if ctx.Err() != nil { // A cancelled launch still ends its guest.
			_ = handle.Kill(context.WithoutCancel(ctx))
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

// stop ends the guest. An unconfirmed shutdown is [workload.ErrUnsaved].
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
			_ = conn.SetDeadline(time.Now().Add(resultLimit))
			_, _ = io.ReadFull(conn, result[:])
		}
	}

	err = handle.await(err)

	switch {
	case err != nil:
		return err
	case operation == 'S' && result[0] != savedResult:
		return workload.ErrUnsaved
	}

	return nil
}

// filesLeft reports what a kill didn't delete. A nil cause and a folder mean
// that the guest ended before the kill.
func (handle *guest) filesLeft(cause error) error {
	_, err := os.Lstat(handle.dir)

	switch {
	case !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("%w: %s is still there: %w",
			workload.ErrFilesLeft, handle.dir, cmp.Or(cause, errEndedFirst))
	case cause != nil: // Only the log is left.
		return fmt.Errorf("%w: %w", workload.ErrFilesLeft, cause)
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

	err := files.Create(filepath.Join(dir, ownerLock))
	if err != nil {
		// Without the lock, only an empty folder is sure to be nobody's.
		_ = os.Remove(dir)

		return errors.Join(err)
	}

	handle.socket = p.controlSocket(dir)
	plan := boot{
		Managed: spec.Owner.Generation != 0, Assets: p.Assets, Cache: p.Cache,
		Socket: handle.socket, Log: handle.logPath, Spec: spec, Key: nil,
	}
	plan.Client = p.client

	if p.Profile != "" {
		plan.Model = &Model{Profile: p.Profile, Socket: p.Link, Log: p.modelLog(dir)}
	}

	lock, err := host.New().TryLock(filepath.Join(dir, ownerLock), files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		err = handle.adoptKey(dir, plan)
		if err == nil {
			go handle.monitor(dir) //nolint:contextcheck,gosec // The supervisor outlasts ctx.
		}

		return err
	}

	if err != nil {
		return errors.Join(err)
	}

	plan.Key = make([]byte, control.KeySize)

	_, err = rand.Read(plan.Key)
	if err == nil {
		err = refuseLost(dir)
	}

	if err == nil {
		handle.key = plan.Key

		err = p.spawn(ctx, handle, lock, plan)
		if err != nil { // The lock says that no other process uses the folder.
			handle.removeFiles(dir)

			err = handle.failed(err)
		}
	}

	// On success, the waiter keeps the lock until it removes the boot assets.
	if err != nil {
		// A concurrent fork can retain the file after Close. Unlock before a retry can adopt it.
		_ = lock.Unlock()
	}

	return errors.Join(err)
}

// removeFiles removes the boot assets, which a killed supervisor leaves. Without a
// manager, it removes the whole directory, unless that's to be kept and no kill
// asked for it.
func (handle *guest) removeFiles(dir string) {
	if handle.owner.Generation != 0 {
		_ = os.Remove(filepath.Join(dir, "control")) // A killed supervisor leaves it too.
	} else if !handle.keep.Load() || handle.kills.Load() > 0 {
		handle.left = removeLocal(dir, handle.logPath, handle.socket)

		return
	}

	removeBoot(dir)
}

// monitor waits for the adopted supervisor to drop its owner lock.
func (handle *guest) monitor(dir string) {
	lock, err := host.New().
		WaitLock(context.Background(), filepath.Join(dir, ownerLock), files.Exclusive)
	if err == nil {
		handle.removeFiles(dir)

		_ = lock.Unlock()
	}

	close(handle.done)
}

// reap waits for the spawned supervisor and removes its boot assets. log is nil
// for a managed one.
func (handle *guest) reap(cmd *exec.Cmd, dir string, lock files.Lock, log *os.File) {
	_ = cmd.Wait()

	// The open file outlasts a supervisor that deletes its own log.
	if log != nil {
		handle.log, _ = io.ReadAll(io.NewSectionReader(log, 0, bootLog))
		handle.failure = endReason(log)
		_ = log.Close()
	}

	handle.removeFiles(dir)

	_ = lock.Unlock() // First, as in watch.

	close(handle.done)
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

// endReason finds at the end of a supervisor's log why the workload ended. It
// returns nil if someone asked for the end, or if there's no log or no reason.
func endReason(log *os.File) error {
	info, err := log.Stat()
	if err != nil {
		return nil //nolint:nilerr // A log that nobody can read has no reason.
	}

	start := max(0, info.Size()-reasonLog)
	data, _ := io.ReadAll(io.NewSectionReader(log, start, reasonLog))

	var reason error

	for line := range strings.Lines(string(data)) {
		_, why, found := strings.Cut(line, errEnded.Error()+": ")
		if found {
			reason = fmt.Errorf("%w: %s", errEnded, strings.TrimSpace(why))
		}
	}

	return reason
}

// explain replaces the error of a broken connection to a local workload with the
// reason, if the workload has ended or does so in a moment. A lost running
// command keeps its error when the log has no reason. An answer from its guest
// stays as it is.
func (handle *guest) explain(ctx context.Context, err error) error {
	answer, answered := errors.AsType[*control.Error](err)
	if handle.owner.Generation != 0 || ctx.Err() != nil ||
		answered && answer.Code != guestv1.ErrorCodeUnavailable {
		return errors.Join(err)
	}

	if handle.exited(answerLimit) {
		if handle.failure != nil {
			return fmt.Errorf("%w: %w", handle.failure, workload.ErrStopped)
		}

		if errors.Is(err, control.ErrLost) {
			return errors.Join(err)
		}

		return fmt.Errorf("%w, and its log doesn't say why: %w", errEnded, workload.ErrStopped)
	}

	return errors.Join(err)
}

func (handle *guest) adoptKey(dir string, plan boot) error {
	//nolint:gosec // Same private directory as the owner lock.
	existing, err := os.ReadFile(filepath.Join(dir, "spec"))

	var record boot

	//nolint:musttag // Private supervisor schema uses shared workload types.
	if err != nil || json.Unmarshal(existing, &record) != nil ||
		len(record.Key) != control.KeySize {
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

func (p Provider) spawn(ctx context.Context, handle *guest, lock files.Lock, plan boot) error {
	dir := handle.dir

	err := discardBoot(dir)
	if err != nil {
		return err
	}

	err = handle.stageBoot(ctx, dir, plan, p.imageSource())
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

	var output *os.File
	if handle.owner.Generation == 0 {
		output, err = handle.openSupervisorLog()
		if err != nil {
			return err
		}

		cmd.Stdout, cmd.Stderr = output, output
	}

	process.Detach(cmd)

	err = p.startSupervisor(cmd, lock, plan.Spec.Labels[idLabel])
	if err != nil {
		_ = output.Close() // It fails for a managed one, which has none.
		_ = os.RemoveAll(dir)

		return errors.Join(err)
	}

	handle.child = cmd.Process
	go handle.reap(cmd, dir, lock, output)

	return nil
}

// startSupervisor keeps the named worker's slot locked across a worker crash.
// The supervisor inherits the slot after the owner lock and attachment pipe.
func (p Provider) startSupervisor(cmd *exec.Cmd, lock files.Lock, workloadID string) error {
	lock.ShareWith(cmd)

	if p.client != nil {
		cmd.ExtraFiles = append(cmd.ExtraFiles, p.life)
	}

	if p.Worker != "" {
		path := p.workerLock()

		slot, err := host.New().TryLock(path, files.Exclusive)
		if err != nil {
			return fmt.Errorf("reserve worker slot: %w", err)
		}

		defer func() { _ = slot.Close() }()

		err = os.WriteFile(path, []byte(workloadID), privateFile)
		if err != nil {
			return fmt.Errorf("record worker workload: %w", err)
		}

		slot.ShareWith(cmd)
	}

	return errors.Join(cmd.Start())
}

// imageSource is where a boot gets its images, with progress and telemetry for the caller.
func (p Provider) imageSource() source {
	images := p.images
	images.fetcher.Progress = new(vmimage.Progress)
	images.fetcher.Progress.Out = p.Progress
	images.fetcher.Telemetry = p.Telemetry

	return images
}

// reset removes a previous boot's files and names a managed guest's first
// owner.
func (handle *guest) reset(dir string) error {
	for _, name := range []string{
		workDisk, scratchDisk, "control", "pid", processRecord, exitedRecord,
		imageFile, vmImageFile,
	} {
		_ = os.Remove(filepath.Join(dir, name))
	}

	if handle.owner.Generation == 0 {
		return nil
	}

	return writeFence(filepath.Join(dir, fenceRecord), handle.owner)
}

// stageBoot replaces the last boot's records and fetches the images for a new supervisor.
func (handle *guest) stageBoot(ctx context.Context, dir string, plan boot, images source) error {
	err := handle.reset(dir)
	// The record precedes the fetch: the owner lock already reads as live.
	if err == nil {
		err = writeBoot(dir, plan)
	}

	if err != nil {
		return errors.Join(err)
	}

	images.fetcher.Reporter = launchLog{handle}

	return provision(ctx, dir, plan, images)
}

// launchLog gets the faults of a launch, before there's a supervisor.
type launchLog struct{ handle *guest }

// Report writes to the log that the supervisor of a local workload goes on with.
func (l launchLog) Report(ctx context.Context, report faults.Report) {
	log := slog.Default()

	if l.handle.owner.Generation == 0 {
		// The supervisor needs the same file, so the launch fails if it doesn't open.
		file, err := l.handle.openSupervisorLog()
		if err != nil {
			return
		}

		defer func() { _ = file.Close() }()

		log = slog.New(slog.NewJSONHandler(file, nil))
	}

	faults.LogReporter{Log: log}.Report(ctx, report)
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
	// A root refuses a link that leads out of it.
	folder, err := os.OpenRoot(filepath.Dir(handle.logPath))
	if err != nil {
		return nil, errors.Join(err)
	}

	defer func() { _ = folder.Close() }()

	output, err := folder.OpenFile(
		filepath.Base(handle.logPath), os.O_CREATE|os.O_RDWR|os.O_APPEND, privateFile,
	)

	return output, errors.Join(err)
}
