// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/retry"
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

// Provider keeps one private control socket per workload from the server.
type Provider struct {
	Binary, Assets, State string
	Cache, Logs, Sockets  string

	// Progress gets the progress of image fetches, for a person. Nil keeps quiet.
	Progress io.Writer
	// Telemetry records the calls of image fetches. Nil records nothing.
	Telemetry *retry.Telemetry //exhaustruct:optional
	images    source           // Set only by tests.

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

	// VMImage is the path of a local VM image archive to boot in place of the
	// pinned registry image. Empty fetches the pinned image.
	//exhaustruct:optional
	VMImage string

	//exhaustruct:optional
	Link string // The server's link.sock, for a workload with a profile.

	//exhaustruct:optional
	life *os.File // The end of the worker's pipe that the supervisor reads.
	//exhaustruct:optional
	launch time.Duration // Set only by tests, in place of launchLimit.
	//exhaustruct:optional
	slack time.Duration // Set only by tests, in place of stopSlack.
	//exhaustruct:optional
	release func(ctx context.Context, path string) error // Set only by tests.
	// vouch gets what a supervisor needs for the workload API right before it starts,
	// and refuses one whose instance has a reason to end by then.
	//exhaustruct:optional
	vouch func(context.Context) (handover.Access, error)
	//exhaustruct:optional
	reissue Reissue // Asks the server once, for vouch.
	//exhaustruct:optional
	start func(*exec.Cmd) error // Set only by tests, in place of (*exec.Cmd).Start.
	//exhaustruct:optional
	leave func(context.Context, *exec.Cmd, string) error // Set only by tests.
}

type guest struct {
	stops   atomic.Int32 // Stops in progress, or that ended the guest.
	kills   atomic.Int32 // Kills in progress, or that ended the guest.
	child   *os.Process  // Set only for a supervisor this worker started.
	dir     string
	logPath string
	socket  string
	key     []byte
	done    chan struct{}
	failure error  // Why the workload ended, if the log says so. Set before done closes.
	log     []byte // What our own supervisor logged, once done is closed.
	// Where that goes if the instance fails.
	failedLog string
	dialed    func()      // Set only by tests, to delay a request.
	keep      atomic.Bool // Only a kill deletes the folder.
	managed   bool        // It's from the server, so its folder always stays.
	// life is where the worker writes what such a supervisor boots with.
	life *os.File
	// unit names the supervisor's own unit on a system that has those.
	unit string
	// ungiven is why that supervisor didn't get what the worker writes into the pipe.
	ungiven error
}

// RunInstance boots the instance from the server in the folder of instance, once, if it's
// due and the worker has the room. run is the current one of the worker's program,
// which the boot names to the server. reissue gets what its supervisor needs for the
// workload API, once the images are there.
func (p Provider) RunInstance(
	ctx context.Context, instance workloads.Folder, run int64, room func(context.Context) bool,
	reissue Reissue,
) error {
	p.reissue = reissue

	return p.bootOnce(ctx, instance, run, room, p.launchInstance)
}

// CheckScope says why a supervisor would end with this program, if it would.
func (p Provider) CheckScope(ctx context.Context) error {
	return p.leaveService(ctx, exec.CommandContext(ctx, "true"), "")
}

// leaveService is [osdrivers.LeaveService], or what a test has in its place.
func (p Provider) leaveService(ctx context.Context, command *exec.Cmd, unit string) error {
	leave := osdrivers.LeaveService
	if p.leave != nil {
		leave = p.leave
	}

	err := leave(ctx, command, unit)
	// That one has its own words.
	if err != nil && !errors.Is(err, workloads.ErrNoBreakaway) {
		err = fmt.Errorf("%w: %w", workloads.ErrNoScope, err)
	}

	return err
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

// startLocked starts the supervisor of the folder whose lock the caller holds,
// and hands the lock over to it.
func (p Provider) startLocked(
	ctx context.Context, handle *guest, lock *files.Lock, plan boot,
) error {
	dir := handle.dir
	plan.Key = make([]byte, control.KeySize)

	_, err := rand.Read(plan.Key)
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

// removeFiles removes only the boot assets, which a killed supervisor leaves.
func (handle *guest) removeFiles(dir string) {
	removeBoot(dir)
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

	_ = lock.Unlock()

	close(handle.done)
}

func (p Provider) spawn(ctx context.Context, handle *guest, lock *files.Lock, plan boot) error {
	dir := handle.dir

	var given handover.Access

	err := handle.stageBoot(ctx, dir, plan, p.imageSource())
	if err == nil && p.vouch != nil {
		given, err = p.vouch(ctx)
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

	// Also a worker that's stopping starts the supervisor outside its service.
	err = p.leaveService(context.WithoutCancel(ctx), cmd, handle.unit)
	if err != nil {
		return err
	}

	output, err := handle.openSupervisorLog()
	if err != nil {
		return err
	}

	cmd.Stdout, cmd.Stderr = output, output

	process.Detach(cmd)

	err = p.startSupervisor(cmd, lock)
	if err != nil {
		_ = output.Close()

		return errors.Join(err)
	}

	handle.child = cmd.Process
	go handle.reap(cmd, dir, lock, output)

	if p.vouch != nil {
		// A supervisor that got nothing ends without a boot, and ready says so.
		handle.ungiven = p.give(handle, given)
	}

	return nil
}

// imageSource is where a boot gets its images, with progress and telemetry for the caller.
func (p Provider) imageSource() source {
	images := p.images
	images.vmFile = p.VMImage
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
