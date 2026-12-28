// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package localworkload

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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

// imageAccount is the one whose token reads the private image.
const imageAccount = "tbhb-agent"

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
	workloadID, err := service(w.Telemetry).Create(ctx, opts, command, stderr)

	return workloadID, errors.Join(err)
}

// Run boots a workload with opts.Command as its main process and waits for it, as
// [app.Service] says.
func (w Workloads) Run(
	ctx context.Context, opts workload.LocalRun, stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	code, err := service(w.Telemetry).Run(ctx, opts, stdin, stdout, stderr)

	return code, errors.Join(err)
}

// RunMain runs command as the main process of a new workload, copies its output, and
// removes the workload, as [app.Service] says.
func (w Workloads) RunMain(
	ctx context.Context, opts workload.LocalOptions, command []string, stdout, stderr io.Writer,
) (string, int, error) {
	workloadID, code, err := service(w.Telemetry).RunMain(ctx, opts, command, stdout, stderr)

	return workloadID, code, errors.Join(err)
}

// service puts together what the calls for local workloads need.
func service(telemetry *faults.Telemetry) app.Service {
	return app.Service{
		Host:        newHost(telemetry),
		ModelSocket: llmlink.Probe{Validate: config.CheckModelSocket},
		Signals:     signals.New(),
		Terminal:    terminaltool.Terminal{},
		Repository:  gitbundle.Repository{},
		Unavailable: programs.Driver{}.CheckWorkloads(),
	}
}

// View describes one local workload.
func (Workloads) View(ctx context.Context, workloadID string) (workload.LocalView, error) {
	view, err := service(nil).View(ctx, workloadID)

	return view, errors.Join(err)
}

// List describes the local workloads, newest first.
func (Workloads) List(ctx context.Context) ([]workload.Local, error) {
	found, err := service(nil).List(ctx)

	return found, errors.Join(err)
}

// Exec runs args in a live local workload. A nil stdin gives it an empty input.
func (Workloads) Exec(ctx context.Context, workloadID string, args []string,
	stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	code, err := service(nil).Exec(ctx, workloadID, args, stdin, stdout, stderr)

	return code, errors.Join(err)
}

// Shell opens a terminal in a live local workload.
func (Workloads) Shell(ctx context.Context, workloadID, terminalType string,
	stdin *os.File, stdout, stderr io.Writer,
) (int, error) {
	code, err := service(nil).Shell(ctx, workloadID, terminalType, stdin, stdout, stderr)

	return code, errors.Join(err)
}

// Delete stops a local workload whose supervisor runs, or discards one without.
// Either way, its folder and disks are removed.
func (Workloads) Delete(ctx context.Context, workloadID string) error {
	return errors.Join(service(nil).Delete(ctx, workloadID))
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
