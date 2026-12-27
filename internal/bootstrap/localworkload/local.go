// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package localworkload

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/diskspace"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/program"
)

const (
	workloadLabel = "afakt.workload"
	imageAccount  = "tbhb-agent" // Whose token reads the private image.
)

var (
	errBooting     = errors.New("still booting: wait for it to start, then run the command again")
	errModelSocket = errors.New(
		"the server's socket for model requests is missing, or not private to you. " +
			"Restart the server with the same AFAKT_STORAGE_ASSETS as this command. " +
			"If that doesn't help, the server's log has the reason",
	)
)

// Workloads manages local workloads across command invocations.
type Workloads struct {
	//exhaustruct:optional
	answerWait time.Duration // Set only by tests.
	// Telemetry records the calls of Create and Run. Nil records nothing.
	Telemetry *faults.Telemetry //exhaustruct:optional
}

// prepare makes the folders and the disks that a new workload needs.
func prepare(local vmprovider.Provider) error {
	err := local.CheckControlPath()
	if err != nil {
		return errors.Join(err)
	}

	for _, folder := range []string{local.Assets, local.State, local.Cache, local.Logs} {
		// An assets folder of the operator's own has no log folder beside it.
		if folder == "" {
			continue
		}

		// A folder that was already there may be open to others.
		err = host.New().MakePrivate(folder)
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(vmprovider.PrepareDisks(local.Assets))
}

func provider(ctx context.Context) (vmprovider.Provider, error) {
	var local vmprovider.Provider

	paths, err := config.LocalFolders(ctx, os.LookupEnv)
	if err != nil {
		return local, errors.Join(err)
	}

	local.Assets, local.State, local.Logs = paths.Assets, paths.State, paths.Logs
	local.Cache, local.Sockets, local.Link = paths.Cache, paths.Runtime, paths.Link

	// Only a person at a terminal sees progress: scripts see nothing new.
	if term.IsTerminal(int(os.Stderr.Fd())) {
		local.Progress = os.Stderr
	}

	return local, nil
}

// checkLink refuses a link.sock that no server can have, before anything boots. The
// supervisor could only log it.
//
//nolint:forbidigo // A probe with a limit of 1 second, for a running server.
func checkLink(ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("an LLM profile needs an absolute AFAKT_STORAGE_ASSETS: %w",
			os.ErrInvalid)
	}

	err := config.CheckSocket(path)
	if err != nil {
		return fmt.Errorf("%w: set AFAKT_STORAGE_ASSETS to a shorter absolute path, "+
			"or use a shorter HOME", err)
	}

	err = host.New().CheckOwnedDir(filepath.Dir(path))
	if err != nil {
		return faults.Wrap(faults.ModelSocketMissing, "", errModelSocket)
	}

	owner, err := files.SocketOwner(path, host.Owner)
	if err != nil || owner != os.Geteuid() {
		return faults.Wrap(faults.ModelSocketMissing, "", errModelSocket)
	}

	dialer := net.Dialer{Timeout: time.Second} //nolint:exhaustruct_v5 // Defaults fit a probe.

	conn, err := dialer.DialContext(ctx, "unix", path)
	if err == nil {
		_ = conn.Close()

		return nil
	}

	if errors.Is(err, syscall.ECONNREFUSED) {
		return faults.Wrap(faults.ModelSocketMissing, "", errModelSocket)
	}

	return nil
}

// WaitWorker waits for the last supervisor of this named worker.
func WaitWorker(ctx context.Context, log func(string, ...any), name string) error {
	local, err := provider(ctx)
	if err != nil {
		return err
	}

	return errors.Join(local.WaitWorker(ctx, log, name))
}

// Create boots a new unmanaged workload and returns its ID. A command becomes
// its main process. Repository copy messages go to stderr.
func (w Workloads) Create(
	ctx context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	if opts.Repository != "" {
		return w.createWithRepository(ctx, opts, command, stderr)
	}

	return create(
		ctx,
		opts,
		command,
		func(local vmprovider.Provider, spec workload.WorkloadSpec) error {
			local.Telemetry = w.Telemetry
			_, err := local.Launch(ctx, spec)

			return errors.Join(err)
		},
	)
}

// Run boots a workload with opts.Command as its main process and waits for it.
// opts.Remove deletes the workload afterwards. Without it, the new ID goes to
// stderr. A nil stdin gives the command an empty input. With a terminal in
// opts.Streams, stdin is that one, and it's in raw mode while the command runs.
func (w Workloads) Run(
	ctx context.Context, opts workload.LocalRun, stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	signals, ignore := interrupts()
	defer ignore()

	var (
		attached   *vmprovider.Attached
		workloadID string
	)

	// The same signals cancel ctx, and so does a closed terminal until the
	// command has started. A canceled launch leaves no workload.
	launching, stop := hangup(ctx)
	defer stop()

	_, err := create(launching, opts.Options, opts.Command,
		func(local vmprovider.Provider, spec workload.WorkloadSpec) error {
			workloadID = spec.Labels[workloadLabel]
			spec.Streams = opts.Streams

			// The ID must be out before anything can take the terminal away.
			if !opts.Remove {
				_, err := fmt.Fprintln(stderr, spec.Labels[workloadLabel])
				if err != nil {
					return errors.Join(err)
				}
			}

			local.Telemetry = w.Telemetry
			launched, err := local.Run(launching, spec, vmprovider.Client{Remove: opts.Remove})
			attached = launched

			return errors.Join(err)
		})

	interrupted := launching.Err() != nil
	// From here on a hangup ends afakt, and the supervisor sees it go.
	stop()

	if interrupted {
		if attached != nil {
			err = app.DeletionAdvice(workloadID, attached.Remove(context.WithoutCancel(ctx)))
		}

		return 0, errors.Join(app.ErrInterrupted, err)
	}

	if err != nil || attached == nil {
		return 0, errors.Join(err)
	}

	code, err := app.Attend(ctx, attached, terminaltool.Terminal{}, workloadID, opts,
		stdin, stdout, stderr, signals)

	return code, errors.Join(err)
}

// RunMain runs command as the main process of a new workload, without a terminal
// or input, copies its output, and removes the workload. The end of ctx stops the
// workload. The exit status is -1 if nobody knows it. With a known status, an error
// means that the removal isn't confirmed. Without one, [workload.ErrNotStarted]
// says that the process certainly didn't run. A write to stdout or stderr that
// doesn't return keeps the end of ctx from reaching the removal.
func (w Workloads) RunMain(
	ctx context.Context, opts workload.LocalOptions, command []string, stdout, stderr io.Writer,
) (string, int, error) {
	var (
		attached   *vmprovider.Attached
		workloadID string
	)

	_, err := create(ctx, opts, command,
		//coverage:ignore Only a real hypervisor runs a VM, as TestRunMain does.
		func(local vmprovider.Provider, spec workload.WorkloadSpec) error {
			workloadID = spec.Labels[workloadLabel]
			local.Telemetry = w.Telemetry
			launched, err := local.Run(ctx, spec, vmprovider.AgentClient(opts.Worker))
			attached = launched

			return errors.Join(err)
		})
	if err != nil || attached == nil { // The linter can't tell that launch sets it.
		return workloadID, app.UnknownStatus, errors.Join(workload.ErrNotStarted, err)
	}

	code, err := app.AttendHeadless(ctx, attached, stdout, stderr)

	return workloadID, code, errors.Join(err)
}

// interrupts gets each Ctrl-C and SIGTERM until ignore is called.
func interrupts() (<-chan os.Signal, func()) {
	const firstAndSecond = 2

	signals := make(chan os.Signal, firstAndSecond)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	return signals, func() { signal.Stop(signals) }
}

// hangup returns ctx, also canceled by SIGHUP unless the caller ignores that,
// as under nohup.
func hangup(ctx context.Context) (context.Context, context.CancelFunc) {
	if signal.Ignored(syscall.SIGHUP) {
		return context.WithCancel(ctx)
	}

	return signal.NotifyContext(ctx, syscall.SIGHUP)
}

// create prepares a new workload that runs command, and launch boots it.
func create(ctx context.Context, opts workload.LocalOptions, command []string,
	launch func(vmprovider.Provider, workload.WorkloadSpec) error,
) (string, error) {
	err := app.CheckCommand(command)
	if err != nil {
		return "", errors.Join(err)
	}

	local, err := provider(ctx)
	if err != nil {
		return "", err
	}

	if opts.LLMProfile != "" {
		err = checkLink(ctx, local.Link)
		if err != nil {
			return "", err
		}

		local.Profile = opts.LLMProfile
	}

	local.Binary, err = program.Find("afakt-workload")
	if err != nil {
		return "", errors.Join(err)
	}

	err = prepare(local)
	if err != nil {
		return "", err
	}

	err = checkSpace(local.State, diskspace.Free)
	if err != nil {
		return "", err
	}

	return start(local, opts, command, launch)
}

// start gives the new workload an ID and launches it.
func start(local vmprovider.Provider, opts workload.LocalOptions, command []string,
	launch func(vmprovider.Provider, workload.WorkloadSpec) error,
) (string, error) {
	ref, err := resolveImage(opts.Image, local.Assets)
	if err != nil {
		return "", err
	}

	workloadID := rand.Text()

	var spec workload.WorkloadSpec

	spec.Labels = map[string]string{workloadLabel: workloadID}
	spec.ImageRef = ref
	spec.Command = command
	spec.AllowPrivate = slices.Clone(opts.AllowPrivate)

	err = app.DeletionAdvice(workloadID, launch(local, spec))
	if errors.Is(err, workload.ErrStopped) {
		// The guest's console is lost, so name the likely cause.
		return "", fmt.Errorf("stopped while booting: if the log doesn't say why, "+
			"the image may lack a tool, or check %s: %w",
			filepath.Join(local.Assets, "workspace.ext4"), err)
	}

	if err != nil {
		return "", errors.Join(err)
	}

	return workloadID, nil
}

func resolveImage(image, assets string) (string, error) {
	if image != "" {
		ref, err := vmprovider.NormalizeImage(image)

		return ref, errors.Join(err)
	}

	// A prepared offline fixture contains the digest of its Alpine image.
	data, err := os.ReadFile(filepath.Join(assets, "digest")) //nolint:gosec // Operator assets dir.
	if err == nil {
		return "alpine@" + strings.TrimSpace(string(data)), nil
	}

	if errors.Is(err, os.ErrNotExist) {
		return "alpine", nil
	}

	return "", errors.Join(err)
}

// entrance reaches the workloads on this computer for the use cases.
type entrance struct {
	limit time.Duration // Replaces the use case's own limit in tests.
}

// Enter finds a live workload whose main process hasn't ended. It gives a silent
// one until wait to answer.
//
//nolint:ireturn // The provider returns the Guest port.
func (e entrance) Enter(
	ctx context.Context, workloadID string, wait time.Duration,
) (port.Guest, error) {
	guest, err := live(ctx, workloadID, cmp.Or(e.limit, wait))
	if err != nil {
		return nil, err
	}

	status, ended, err := e.Exited(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	if ended {
		return nil, hasEnded(workloadID, status)
	}

	return guest, nil
}

// Exited returns the status of the workload's main process, if that has ended.
func (entrance) Exited(ctx context.Context, workloadID string) (int, bool, error) {
	local, err := provider(ctx)
	if err != nil {
		return 0, false, err
	}

	status, ended, err := local.Exited(workloadID)

	return status, ended, errors.Join(err)
}

func hasEnded(workloadID string, status int) error {
	return fmt.Errorf("workload %q: its main process has ended with status %d: %w",
		workloadID, status, workload.ErrStopped)
}

//nolint:ireturn // The provider returns the Guest port.
func find(ctx context.Context, workloadID string) (port.Guest, error) {
	local, lost, err := lookup(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	if lost {
		status, ended, _ := local.Exited(workloadID)
		if ended {
			return nil, hasEnded(workloadID, status)
		}

		cause := "its supervisor is gone"

		reason := local.EndReason(workloadID)
		if reason != nil {
			cause += ": " + reason.Error()
		}

		return nil, fmt.Errorf("workload %q is lost: %s: run "+
			"'afakt workload delete --local %s' to delete it and its data: %w",
			workloadID, cause, workloadID, workload.ErrStopped)
	}

	guest, err := local.Adopt(workloadID) //nolint:contextcheck // Its watch outlives the caller.
	if err != nil {
		return nil, fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return guest, nil
}

// live finds a workload that can take a command, and gives a silent one until
// limit to answer.
//
//nolint:ireturn // The provider returns the Guest port.
func live(ctx context.Context, workloadID string, limit time.Duration) (port.Guest, error) {
	guest, err := find(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	local, err := provider(ctx)
	if err != nil {
		return nil, err
	}

	if local.Booting(workloadID) {
		return nil, fmt.Errorf("workload %q is %w", workloadID, errBooting)
	}

	err = vmprovider.Await(ctx, guest, limit)
	if err != nil {
		return nil, fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return guest, nil
}

// lookup says whether the supervisor of the workload with this ID is gone.
func lookup(ctx context.Context, workloadID string) (vmprovider.Provider, bool, error) {
	local, err := provider(ctx)
	if err != nil {
		return local, false, err
	}

	lost, err := local.Lost(workloadID)
	if err != nil {
		return local, false, refusal(workloadID, err)
	}

	return local, lost, nil
}

// refusal says why a command can't use the workload with this ID.
func refusal(workloadID string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no such local workload %q: %w", workloadID, os.ErrNotExist)
	}

	return fmt.Errorf("workload %q: %w", workloadID, err)
}

// View describes one local workload.
func (Workloads) View(ctx context.Context, workloadID string) (workload.LocalView, error) {
	var view workload.LocalView

	local, err := provider(ctx)
	if err != nil {
		return view, err
	}

	view, err = local.View(workloadID)
	if err != nil {
		return view, refusal(workloadID, err)
	}

	return view, nil
}

// List describes the local workloads, newest first.
func (Workloads) List(ctx context.Context) ([]workload.Local, error) {
	local, err := provider(ctx)
	if err != nil {
		return nil, err
	}

	found, skipped, err := local.List()
	for _, left := range skipped {
		slog.Warn("local workload folder not listed", "folder", left.Dir, "reason", left.Reason)
	}

	return found, errors.Join(err)
}

// Exec runs argv in a live local workload. A nil stdin gives it an empty input.
func (w Workloads) Exec(
	ctx context.Context,
	workloadID string,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
) (int, error) {
	signals, ignore := interrupts()
	defer ignore()

	code, err := app.Exec(ctx, entrance{limit: w.answerWait}, workloadID, args,
		stdin, stdout, stderr, signals)

	return code, errors.Join(err)
}

// Shell opens a terminal in a live local workload.
func (w Workloads) Shell(ctx context.Context, workloadID, terminalType string,
	stdin *os.File, stdout, stderr io.Writer,
) (int, error) {
	signals, ignore := interrupts()
	defer ignore()

	code, err := app.Shell(ctx, entrance{limit: w.answerWait}, terminaltool.Terminal{},
		workloadID, terminalType, stdin, stdout, stderr, signals)

	return code, errors.Join(err)
}

// Delete stops a local workload whose supervisor runs, or discards one without.
// Either way, its folder and disks are removed.
func (Workloads) Delete(ctx context.Context, workloadID string) error {
	local, lost, err := lookup(ctx, workloadID)
	if err != nil {
		return err
	}

	if lost {
		err = local.DiscardLost(workloadID)
		if err != nil {
			return fmt.Errorf("delete workload %q: %w", workloadID, err)
		}

		return nil
	}

	guest, err := find(ctx, workloadID)
	if err != nil {
		return err
	}

	err = guest.Kill(ctx)
	if err != nil && !errors.Is(err, workload.ErrFilesLeft) {
		return fmt.Errorf("delete workload %q: its supervisor holds its lock and didn't stop, "+
			"so its folder is kept: wait a moment and run the command again: %w", workloadID, err)
	}

	return errors.Join(app.DeletionAdvice(workloadID, err))
}

func (w Workloads) createWithRepository(
	ctx context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	copying, stop := hangup(ctx)
	defer stop()

	workloadID, err := app.CreateWithRepository(copying, opts.Repository, stderr,
		gitbundle.Repository{}, repositoryTarget{workloads: w, opts: opts, command: command})

	return workloadID, errors.Join(err)
}

// repositoryTarget is a new workload that gets a copy of a repository.
type repositoryTarget struct {
	workloads Workloads
	opts      workload.LocalOptions
	command   []string
}

//nolint:ireturn // The copy only needs what every guest can do.
func (t repositoryTarget) Launch(
	ctx context.Context, before func() error,
) (string, port.Guest, error) {
	var guest port.Guest

	workloadID, err := create(ctx, t.opts, t.command,
		func(local vmprovider.Provider, spec workload.WorkloadSpec) error {
			err := before()
			if err != nil {
				return err
			}

			local.Telemetry = t.workloads.Telemetry
			guest, err = local.Launch(ctx, spec)

			return errors.Join(err)
		})

	return workloadID, guest, err
}

// ServerPuller returns the private-image puller that this host's server uses.
func ServerPuller() port.ImagePuller { return PullImage }

// PullImage is a [port.ImagePuller].
func PullImage(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	return imagePull{transport: nil, verify: nil}.pull(ctx, token, cache, reference)
}

// imagePull holds what tests replace. The zero value asks GitHub's registry and
// checks who signed the image.
type imagePull struct {
	transport http.RoundTripper
	verify    func(ctx context.Context, digest string, bundles [][]byte, trustDir string) error
}

func (p imagePull) pull(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	digest, err := p.fetch(ctx, token, cache, reference)

	switch {
	case err == nil:
		return digest, nil
	case ctx.Err() != nil:
		return "", errors.Join(ctx.Err())
	}

	return "", pullFailure(err)
}

// fetch fills the cache, and returns the digest whose signature it checked.
func (p imagePull) fetch(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	held, err := imagecache.Use(ctx, cache)
	if err != nil {
		return "", errors.Join(err)
	}
	defer func() { _ = held.Unlock() }()

	// Only the cache is wanted, and not the image's layout.
	layout, err := os.MkdirTemp("", "afakt-image-*")
	if err != nil {
		return "", errors.Join(err)
	}
	defer func() { _ = os.RemoveAll(layout) }()

	verify := p.verify
	if verify == nil {
		verify = releasebundle.VerifyImage
	}

	var (
		signed  string
		fetcher vmimage.Fetcher
	)

	fetcher.Cache, fetcher.Transport = cache, p.transport
	fetcher.Credential.Username, fetcher.Credential.Password = imageAccount, string(token.Reveal())
	fetcher.Verify = func(ctx context.Context, digest string, bundles [][]byte) error {
		signed = digest

		return verify(ctx, digest, bundles, filepath.Join(cache, "sigstore"))
	}

	separator := ":"
	if strings.Contains(reference, ":") { // Only a digest has one.
		separator = "@"
	}

	_, err = fetcher.Image(ctx, workload.PrivateImage+separator+reference, runtime.GOARCH, layout)

	return signed, errors.Join(err)
}

// The errortype analyzer needs these to know how the package uses the types.
var (
	_ error = syscall.Errno(0)
	_ error = (*fs.PathError)(nil)
)

// pullFailure says what went wrong in fixed words, because err can quote the
// registry, a certificate, or an address.
func pullFailure(err error) *port.ImageError {
	kind, reason := port.ErrImagePull, "the registry or the download failed"

	switch {
	case errors.Is(err, releasebundle.ErrSignature), errors.Is(err, vmimage.ErrTooManySignatures),
		errors.Is(err, vmimage.ErrSignatureGone):
		kind, reason = port.ErrImageUnsigned, ""
	case errors.Is(err, errdef.ErrNotFound):
		kind, reason = port.ErrImageNotFound, ""
	case errors.Is(err, registryhttp.ErrRefused):
		kind, reason = port.ErrImageRefused, ""
	case errors.Is(err, releasebundle.ErrTrustedRoot):
		reason = "Sigstore's trusted root can't be loaded"
	case errors.Is(err, registryhttp.ErrOrigin):
		reason = "the registry asked for the sign-in at another address"
	case errors.Is(err, faults.ErrSilent), errors.Is(err, io.ErrUnexpectedEOF),
		errors.Is(err, vmimage.ErrMismatch), errors.Is(err, vmimage.ErrShort):
		reason = "the transfer was interrupted or damaged"
	case errors.Is(err, syscall.ENOSPC):
		reason = "the disk is full"
	case errors.As(err, new(*fs.PathError)):
		reason = "the cache can't be used"
	}

	return &port.ImageError{Kind: kind, Reason: reason}
}
