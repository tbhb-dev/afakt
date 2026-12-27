// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package localworkload

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/diskspace"
	"go.tbhb.dev/afakt/internal/driver/folders"
	programs "go.tbhb.dev/afakt/internal/driver/programs/host"
	signals "go.tbhb.dev/afakt/internal/driver/signals/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	workloadLabel = "afakt.workload"
	imageAccount  = "tbhb-agent" // Whose token reads the private image.
)

// Workloads manages local workloads across command invocations.
type Workloads struct {
	// Telemetry records the calls of Create and Run. Nil records nothing.
	Telemetry *faults.Telemetry //exhaustruct:optional
}

func newHost(telemetry *faults.Telemetry) local.Host {
	return local.Host{
		Folders: func(ctx context.Context) (folders.Folders, error) {
			return config.LocalFolders(ctx, os.LookupEnv)
		},
		Progress: terminaltool.Progress, Free: diskspace.Free, Telemetry: telemetry,
	}
}

// WaitWorker waits for the last supervisor of this named worker.
func WaitWorker(ctx context.Context, log func(string, ...any), name string) error {
	return errors.Join(newHost(nil).Wait(ctx, log, name))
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
		w.Telemetry,
		func(boot app.Boot, start app.Start) error {
			_, err := boot.Launch(ctx, start)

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
	interrupts, ignore := signals.New().Interrupts()
	defer ignore()

	var (
		attached   app.Attached
		workloadID string
	)

	// The same signals cancel ctx, and so does a closed terminal until the
	// command has started. A canceled launch leaves no workload.
	launching, stop, _ := signals.New().Hangup(ctx)
	defer stop()

	_, err := create(launching, opts.Options, opts.Command, w.Telemetry,
		func(boot app.Boot, start app.Start) error {
			workloadID = start.Spec.Labels[workloadLabel]
			start.Spec.Streams, start.Remove = opts.Streams, opts.Remove

			// The ID must be out before anything can take the terminal away.
			if !opts.Remove {
				_, err := fmt.Fprintln(stderr, workloadID)
				if err != nil {
					return errors.Join(err)
				}
			}

			launched, err := boot.Run(launching, start)
			attached = launched

			return errors.Join(err)
		})

	interrupted := context.Cause(launching) != nil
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
		stdin, stdout, stderr, interrupts)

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
		attached   app.Attached
		workloadID string
	)

	_, err := create(ctx, opts, command, w.Telemetry,
		//coverage:ignore Only a real hypervisor runs a VM, as TestRunMain does.
		func(boot app.Boot, start app.Start) error {
			workloadID = start.Spec.Labels[workloadLabel]
			start.Remove, start.Worker = true, opts.Worker
			launched, err := boot.Run(ctx, start)
			attached = launched

			return errors.Join(err)
		})
	if err != nil || attached == nil { // The linter can't tell that launch sets it.
		return workloadID, app.UnknownStatus, errors.Join(workload.ErrNotStarted, err)
	}

	code, err := app.AttendHeadless(ctx, attached, stdout, stderr)

	return workloadID, code, errors.Join(err)
}

// create prepares a new workload that runs command, and launch boots it.
func create(ctx context.Context, opts workload.LocalOptions, command []string,
	telemetry *faults.Telemetry, launch func(app.Boot, app.Start) error,
) (string, error) {
	err := app.CheckCommand(command)
	if err != nil {
		return "", errors.Join(err)
	}

	boot, link, err := newHost(telemetry).Open(ctx)
	if err != nil {
		return "", errors.Join(err)
	}

	if opts.LLMProfile != "" {
		err = llmlink.Probe{Validate: config.CheckModelSocket}.Check(ctx, link)
		if err != nil {
			return "", errors.Join(err)
		}
	}

	disk, err := boot.Prepare(ctx)
	if err != nil {
		return "", errors.Join(err)
	}

	err = checkSpace(disk.Free)
	if err != nil {
		return "", err
	}

	return start(ctx, boot, disk.Template, opts, command, launch)
}

// start gives the new workload an ID and launches it. Its workspace is a copy of
// template.
func start(ctx context.Context, boot app.Boot, template string, opts workload.LocalOptions,
	command []string, launch func(app.Boot, app.Start) error,
) (string, error) {
	ref, err := boot.Resolve(ctx, opts.Image)
	if err != nil {
		return "", errors.Join(err)
	}

	workloadID := rand.Text()

	var start app.Start

	start.Profile = opts.LLMProfile
	start.Spec.Labels = map[string]string{workloadLabel: workloadID}
	start.Spec.ImageRef = ref
	start.Spec.Command = command
	start.Spec.AllowPrivate = slices.Clone(opts.AllowPrivate)

	err = app.DeletionAdvice(workloadID, launch(boot, start))
	if errors.Is(err, workload.ErrStopped) {
		// The guest's console is lost, so name the likely cause.
		return "", fmt.Errorf("stopped while booting: if the log doesn't say why, "+
			"the image may lack a tool, or check %s: %w", template, err)
	}

	if err != nil {
		return "", errors.Join(err)
	}

	return workloadID, nil
}

// service returns what works with the local workloads that exist.
func service() app.Service {
	return app.Service{
		Host: newHost(nil), Signals: signals.New(), Terminal: terminaltool.Terminal{},
		Unavailable: programs.Driver{}.CheckWorkloads(),
	}
}

// View describes one local workload.
func (Workloads) View(ctx context.Context, workloadID string) (workload.LocalView, error) {
	view, err := service().View(ctx, workloadID)

	return view, errors.Join(err)
}

// List describes the local workloads, newest first.
func (Workloads) List(ctx context.Context) ([]workload.Local, error) {
	found, err := service().List(ctx)

	return found, errors.Join(err)
}

// Exec runs args in a live local workload. A nil stdin gives it an empty input.
func (Workloads) Exec(ctx context.Context, workloadID string, args []string,
	stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	code, err := service().Exec(ctx, workloadID, args, stdin, stdout, stderr)

	return code, errors.Join(err)
}

// Shell opens a terminal in a live local workload.
func (Workloads) Shell(ctx context.Context, workloadID, terminalType string,
	stdin *os.File, stdout, stderr io.Writer,
) (int, error) {
	code, err := service().Shell(ctx, workloadID, terminalType, stdin, stdout, stderr)

	return code, errors.Join(err)
}

// Delete stops a local workload whose supervisor runs, or discards one without.
// Either way, its folder and disks are removed.
func (Workloads) Delete(ctx context.Context, workloadID string) error {
	return errors.Join(service().Delete(ctx, workloadID))
}

func (w Workloads) createWithRepository(
	ctx context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	copying, stop, _ := signals.New().Hangup(ctx)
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

	workloadID, err := create(ctx, t.opts, t.command, t.workloads.Telemetry,
		func(boot app.Boot, start app.Start) error {
			err := before()
			if err != nil {
				return err
			}

			guest, err = boot.Launch(ctx, start)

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
