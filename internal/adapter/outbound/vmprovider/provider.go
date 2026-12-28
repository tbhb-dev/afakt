// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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
	"log/slog"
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
	"go.tbhb.dev/afakt/internal/driver/process"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	workDisk    = "work"
	baseDisk    = "base"
	retryDelay  = 20 * time.Millisecond
	launchLimit = 90 * time.Second
	stopLimit   = 4 * time.Second
	bootLog     = 1 << 20 // More than a supervisor logs until the container runs.
	reasonLog   = 1 << 16 // The end of a log, which has the reason for the end.
	// Release this lock with Unlock. A close alone leaves it held while a process
	// that was forked meanwhile still has the file.
	ownerLock = "owner"
)

// errEnded comes before the reason in a supervisor's log, if the workload ended
// without being asked to.
var errEnded = errors.New("the workload ended")

// Provider keeps one private control socket per workload generation.
type Provider struct {
	Binary, Assets, State string
	Cache, Logs, Sockets  string

	// Progress gets the progress of image fetches, for a person. Nil keeps quiet.
	Progress io.Writer
	// Telemetry records the calls of image fetches. Nil records nothing.
	Telemetry *faults.Telemetry //exhaustruct:optional
	images    source            // Set only by tests.

	// PullImage has the server download afakt's private image into Cache, and
	// returns the digest whose signature it checked. Without it, only a named worker
	// starts that image, from its cache.
	//exhaustruct:optional
	PullImage func(ctx context.Context, reference string) (digest string, err error)

	//exhaustruct:optional
	Link string // The server's link.sock, for a workload with a profile.
	//exhaustruct:optional
	Profile string // The LLM profile of a new workload. Empty means none.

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
	remove    bool        // An attached run asked to delete the folder on exit.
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
	handle.remove = p.removes()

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

// removes reports whether an attached run asked to delete the folder on exit.
func (p Provider) removes() bool { return p.client != nil && p.client.Remove }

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

func (p Provider) start(ctx context.Context, handle *guest, spec workload.WorkloadSpec) error {
	dir := handle.dir

	err := atomicfile.Create(filepath.Join(dir, ownerLock))
	if err != nil {
		// Without the lock, only an empty folder is sure to be nobody's.
		_ = os.Remove(dir)

		return errors.Join(err)
	}

	handle.socket = p.controlSocket(dir)
	spec.Resources.Disks = cmp.Or(spec.Resources.Disks, workload.DefaultDiskSizes())
	plan := boot{
		Managed: spec.Owner.Generation != 0, Assets: p.Assets, Templates: "", Cache: p.Cache,
		Socket: handle.socket, Log: handle.logPath, Spec: spec, Key: nil,
	}
	plan.Client = p.client

	if p.Profile != "" {
		plan.Model = &Model{Profile: p.Profile, Socket: p.Link, Log: p.modelLog(dir)}
	}

	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Exclusive)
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
	} else if !handle.keepsFiles() {
		handle.left = removeLocal(dir, handle.logPath, handle.socket)

		return
	}

	removeBoot(dir)
}

func (handle *guest) keepsFiles() bool {
	if handle.kills.Load() > 0 || handle.remove {
		return false
	}

	if handle.keep.Load() {
		return true
	}

	_, exited, err := readExit(handle.dir)

	return exited || err != nil // A status that can't be read is one, too.
}

// monitor waits for the adopted supervisor to drop its owner lock.
func (handle *guest) monitor(dir string) {
	path := filepath.Join(dir, ownerLock)

	lock, err := files.WaitLock(context.Background(), path, files.Exclusive)
	if err == nil {
		handle.removeFiles(dir)

		_ = lock.Unlock()
	}

	close(handle.done)
}

// reap waits for the spawned supervisor and removes its boot assets. log is nil
// for a managed one.
func (handle *guest) reap(cmd *exec.Cmd, dir string, lock *files.Lock, log *os.File) {
	_ = cmd.Wait()

	if cmd.ProcessState.ExitCode() == unrecorded { // The main process may have left work.
		handle.keep.Store(true)
	}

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

func (p Provider) spawn(ctx context.Context, handle *guest, lock *files.Lock, plan boot) error {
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

// imageSource is where a boot gets its images, with progress and telemetry for the caller.
func (p Provider) imageSource() source {
	images := p.images
	images.fetcher.Progress = new(vmimage.Progress)
	images.fetcher.Progress.Out = p.Progress
	images.fetcher.Telemetry, images.pull = p.Telemetry, p.PullImage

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
