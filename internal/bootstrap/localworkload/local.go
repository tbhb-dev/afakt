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
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/diskspace"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/driver/folders"
	signals "go.tbhb.dev/afakt/internal/driver/signals/host"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/program"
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

func newHost() local.Host {
	return local.Host{Folders: func(ctx context.Context) (folders.Folders, error) {
		return config.LocalFolders(ctx, os.LookupEnv)
	}}
}

// WaitWorker waits for the last supervisor of this named worker.
func WaitWorker(ctx context.Context, log func(string, ...any), name string) error {
	return errors.Join(newHost().Wait(ctx, log, name))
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
	interrupts, ignore := signals.New().Interrupts()
	defer ignore()

	var (
		attached   *vmprovider.Attached
		workloadID string
	)

	// The same signals cancel ctx, and so does a closed terminal until the
	// command has started. A canceled launch leaves no workload.
	launching, stop, _ := signals.New().Hangup(ctx)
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

// create prepares a new workload that runs command, and launch boots it.
func create(ctx context.Context, opts workload.LocalOptions, command []string,
	launch func(vmprovider.Provider, workload.WorkloadSpec) error,
) (string, error) {
	err := app.CheckCommand(command)
	if err != nil {
		return "", errors.Join(err)
	}

	local, err := newHost().Open(ctx)
	if err != nil {
		return "", errors.Join(err)
	}

	local.Progress = terminaltool.Progress()

	if opts.LLMProfile != "" {
		err = llmlink.Probe{Validate: config.CheckModelSocket}.Check(ctx, local.Link)
		if err != nil {
			return "", errors.Join(err)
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

// View describes one local workload.
func (Workloads) View(ctx context.Context, workloadID string) (workload.LocalView, error) {
	view, err := newHost().View(ctx, workloadID)

	return view, errors.Join(err)
}

// List describes the local workloads, newest first.
func (Workloads) List(ctx context.Context) ([]workload.Local, error) {
	found, err := newHost().List(ctx)

	return found, errors.Join(err)
}

// Exec runs argv in a live local workload. A nil stdin gives it an empty input.
func (Workloads) Exec(
	ctx context.Context,
	workloadID string,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
) (int, error) {
	interrupts, ignore := signals.New().Interrupts()
	defer ignore()

	code, err := app.Exec(ctx, newHost(), workloadID, args,
		stdin, stdout, stderr, interrupts)

	return code, errors.Join(err)
}

// Shell opens a terminal in a live local workload.
func (Workloads) Shell(ctx context.Context, workloadID, terminalType string,
	stdin *os.File, stdout, stderr io.Writer,
) (int, error) {
	interrupts, ignore := signals.New().Interrupts()
	defer ignore()

	code, err := app.Shell(ctx, newHost(), terminaltool.Terminal{},
		workloadID, terminalType, stdin, stdout, stderr, interrupts)

	return code, errors.Join(err)
}

// Delete stops a local workload whose supervisor runs, or discards one without.
// Either way, its folder and disks are removed.
func (Workloads) Delete(ctx context.Context, workloadID string) error {
	return errors.Join(newHost().Delete(ctx, workloadID))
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
