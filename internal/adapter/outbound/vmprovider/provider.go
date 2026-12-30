// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/worker"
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

// Provider keeps one private control socket per workload.
type Provider struct {
	Binary, Assets, State string
	Cache, Logs, Sockets  string

	// Progress gets the progress of image fetches, for a person. Nil keeps quiet.
	Progress io.Writer
	// Telemetry records the calls of image fetches. Nil records nothing.
	Telemetry *faults.Telemetry //exhaustruct:optional
	images    source            // Set only by tests.

	// Managed says that the folders are for workloads from the server.
	//exhaustruct:optional
	Managed bool
	//exhaustruct:optional
	records atomicfile.Writer // Fails only in tests.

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
	//exhaustruct:optional
	slack time.Duration // Set only by tests, in place of stopSlack.
	//exhaustruct:optional
	lastLook func() error // Refuses a supervisor right before it starts.
}
type guest struct {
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
	keep      atomic.Bool // Only a kill deletes the folder.
	remove    bool        // An attached run asked to delete the folder on exit.
	left      error       // Why files stayed. Set before done closes.
}

// Launch boots a new guest in a new folder, and fails if the folder exists.
//
//nolint:ireturn // VMProvider returns the Guest port.
func (p Provider) Launch(ctx context.Context, spec workload.WorkloadSpec) (app.Guest, error) {
	if p.Managed {
		return nil, errManagedLaunch
	}

	err := os.MkdirAll(p.State, privateDir)
	if err != nil {
		return nil, errors.Join(err)
	}

	dir := p.Folder(cmp.Or(spec.Labels[idLabel], randomID()))

	handle := new(guest)
	handle.dir = dir
	handle.logPath, handle.failedLog = p.supervisorLog(dir), p.failedLog(dir)
	handle.done = make(chan struct{})
	handle.remove = p.removes()

	err = os.Mkdir(dir, privateDir)
	if err != nil { // A folder that exists may hold the only copy of someone's work.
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

	return handle, nil
}

// RunStart boots the start from the server in the folder of start, once, if it's
// due and the worker has the room.
func (p Provider) RunStart(
	ctx context.Context, start worker.Folder, room func(context.Context) bool,
) error {
	return p.bootOnce(ctx, start, room, p.launchStart)
}

// launchStart starts the supervisor of a start that's due.
func (p Provider) launchStart(_ context.Context, lock *files.Lock, _ due) error {
	return errors.Join(errManagedLaunch, lock.Unlock())
}

// removes reports whether an attached run asked to delete the folder on exit.
func (p Provider) removes() bool { return p.client != nil && p.client.Remove }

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
	handle.socket = p.controlSocket(dir)
	spec.Resources.Disks = cmp.Or(spec.Resources.Disks, workload.DefaultDiskSizes())
	plan := boot{
		Assets: p.Assets, Templates: "", Cache: p.Cache,
		Socket: handle.socket, Log: handle.logPath, Spec: spec, Key: nil,
	}
	plan.Client = p.client

	if p.Profile != "" {
		plan.Model = &Model{Profile: p.Profile, Socket: p.Link, Log: p.modelLog(dir)}
	}

	var lock *files.Lock

	path := filepath.Join(dir, ownerLock)

	err := atomicfile.Create(path)
	if err == nil {
		lock, err = files.TryLock(path, files.Exclusive)
	}

	if err != nil {
		// The folder is new, so at most the lock's file is in it.
		_ = os.Remove(path)
		_ = os.Remove(dir)

		return errors.Join(err)
	}

	plan.Key = make([]byte, control.KeySize)

	_, err = rand.Read(plan.Key)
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
		_ = lock.Unlock()
	}

	return errors.Join(err)
}

// removeFiles removes the whole directory, unless that's to be kept and no kill asked
// for it. Then it only removes the boot assets, which a killed supervisor leaves.
func (handle *guest) removeFiles(dir string) {
	if !handle.keepsFiles() {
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

// reap waits for the spawned supervisor and removes its boot assets.
func (handle *guest) reap(cmd *exec.Cmd, dir string, lock *files.Lock, log *os.File) {
	_ = cmd.Wait()

	if cmd.ProcessState.ExitCode() == unrecorded { // The main process may have left work.
		handle.keep.Store(true)
	}

	// The open file outlasts a supervisor that deletes its own log.
	handle.log, _ = io.ReadAll(io.NewSectionReader(log, 0, bootLog))
	handle.failure = endReason(log)
	_ = log.Close()

	handle.removeFiles(dir)

	_ = lock.Unlock() // First, as in watch.

	close(handle.done)
}

// explain replaces the error of a broken connection to a local workload with the
// reason, if the workload has ended or does so in a moment. A lost running
// command keeps its error when the log has no reason. An answer from its guest
// stays as it is.
func (handle *guest) explain(ctx context.Context, err error) error {
	answer, answered := errors.AsType[*control.Error](err)
	if ctx.Err() != nil ||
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

func (p Provider) spawn(ctx context.Context, handle *guest, lock *files.Lock, plan boot) error {
	dir := handle.dir

	err := handle.stageBoot(ctx, dir, plan, p.imageSource())
	if err == nil && p.lastLook != nil {
		err = p.lastLook()
	}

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

	output, err := handle.openSupervisorLog()
	if err != nil {
		return err
	}

	cmd.Stdout, cmd.Stderr = output, output

	process.Detach(cmd)

	err = p.startSupervisor(cmd, lock, plan.Spec.Labels[idLabel])
	if err != nil {
		_ = output.Close()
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

// stageBoot writes the boot record and fetches the images for a new supervisor.
func (handle *guest) stageBoot(ctx context.Context, dir string, plan boot, images source) error {
	// The record precedes the fetch: the owner lock already reads as live.
	err := writeBoot(dir, plan)
	if err != nil {
		return errors.Join(err)
	}

	images.fetcher.Reporter = launchLog{handle}

	return provision(ctx, dir, plan, images)
}
