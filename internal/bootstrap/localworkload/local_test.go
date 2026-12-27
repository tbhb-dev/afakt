// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package localworkload //nolint:testpackage // Test the private workload matching predicate.

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	askSupervisor = "AFAKT_TEST_ASK_SUPERVISOR"
	trueCommand   = "true"
	notStarted    = "no command was started in the workload" // Written out again here.
)

// With the variable set, a copy of this test only looks for its supervisor. It
// never runs the tests again.
func TestMain(m *testing.M) {
	if _, ok := os.LookupEnv(askSupervisor); !ok {
		os.Exit(m.Run())
	}

	_, err := create(context.Background(), workload.LocalOptions{Image: ""}, nil, nil)
	if err != nil {
		_, _ = os.Stdout.WriteString(err.Error())
	}
}

// The command is a link through another one, and no supervisor is beside it. So
// create fails before it makes a folder.
func TestMissingSupervisorOfInstalledVersion(t *testing.T) {
	t.Parallel()

	root, rootErr := filepath.EvalSymlinks(t.TempDir())
	version, command := filepath.Join(root, "versions", "v1"), filepath.Join(root, "bin", "afakt")

	self, selfErr := os.Executable()
	program, readErr := os.ReadFile(filepath.Clean(self))

	err := errors.Join(rootErr, selfErr, readErr,
		os.MkdirAll(version, 0o700), os.Mkdir(filepath.Dir(command), 0o700),
		os.Symlink(version, filepath.Join(root, "current")),
		os.Symlink(filepath.Join(root, "current", "afakt"), command))

	// Another child can inherit the writer and make exec fail on Linux.
	syscall.ForkLock.RLock()

	//nolint:gosec // A program has to be executable.
	err = errors.Join(err, os.WriteFile(filepath.Join(version, "afakt"), program, 0o700))

	syscall.ForkLock.RUnlock()

	if err != nil {
		t.Fatal(err)
	}

	child := exec.CommandContext(t.Context(), command) //nolint:gosec // The test's own copy.
	child.Env = []string{askSupervisor + "=1", "HOME=" + root}

	out, err := child.CombinedOutput()
	_, made := os.Stat(filepath.Join(root, "Library"))

	want := "afakt-workload is missing from " + version + ": install the release again"
	if err != nil || string(out) != want || !errors.Is(made, os.ErrNotExist) {
		t.Errorf("create says %q, want %q: %v, %v", out, want, err, made)
	}
}

func TestFolders(t *testing.T) {
	t.Setenv("HOME", "/Users/"+strings.Repeat("u", 31))
	t.Setenv("XDG_RUNTIME_DIR", "/tmp")
	t.Setenv("AFAKT_STORAGE_ASSETS", "")
	file := filepath.Join(t.TempDir(), "config.toml")
	t.Setenv("AFAKT_CONFIG", file)

	err := os.WriteFile(file, nil, 0o600)
	local, load := newHost().Open(t.Context())
	paths := []string{local.Assets, local.State, local.Logs, local.Cache, local.Sockets}

	if errors.Join(err, load, local.CheckControlPath()) != nil ||
		slices.ContainsFunc(paths, func(path string) bool { return !filepath.IsAbs(path) }) ||
		local.State == local.Logs {
		t.Fatal(local, err, load)
	}

	t.Setenv("TMPDIR", "/ignored")

	err = os.WriteFile(file, []byte("[storage]\nassets='/custom'"), 0o600)
	alt, load := newHost().Open(t.Context())

	if errors.Join(err, load) != nil || alt.Assets != "/custom" || alt.Sockets != local.Sockets ||
		alt.Cache != local.Cache {
		t.Fatal(alt, err, load)
	}
}

func TestAssetsOverride(t *testing.T) {
	t.Setenv("AFAKT_STORAGE_ASSETS", "/assets")

	local, err := newHost().Open(t.Context())
	// No supervisor is beside this test, so create fails before it makes a folder.
	_, missing := create(t.Context(), workload.LocalOptions{Image: ""}, nil, nil)
	if err != nil || missing == nil || local.State != "/assets/local" {
		t.Fatal(local, err)
	}

	for _, home := range []string{"", "relative"} {
		t.Setenv("HOME", home)

		_, err = newHost().Open(t.Context())
		if !errors.Is(err, os.ErrInvalid) || !strings.Contains(err.Error(), "HOME") {
			t.Fatal(home, err)
		}
	}
}

// An assets folder of the operator's own has a cache folder and no log folder.
func checkOwnAssets(t *testing.T) {
	t.Helper()

	own, load := newHost().Open(t.Context())
	//nolint:gosec // The folder starts open to others.
	open := errors.Join(os.MkdirAll(own.Cache, 0o700), os.Chmod(own.Cache, 0o755))
	made := prepare(own)

	info, err := os.Stat(own.Cache)
	if errors.Join(load, open, made, err) != nil || info == nil || own.Logs != "" ||
		info.Mode().Perm() != 0o700 {
		t.Fatal(own, info, load, open, made, err)
	}
}

// prepare closes an open folder. 70 bytes of socket folder fit the socket limit.
func TestPrepare(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", "/tmp")
	t.Setenv("AFAKT_STORAGE_ASSETS", t.TempDir())
	checkOwnAssets(t)

	var local vmprovider.Provider

	local.Assets, local.Cache, local.Logs = t.TempDir(), t.TempDir(), t.TempDir()
	local.State, local.Sockets = filepath.Join(local.Assets, "local"), "/"+strings.Repeat("a", 69)

	//nolint:gosec // The folder starts open to others.
	err := errors.Join(os.Chmod(local.Assets, 0o755), prepare(local))
	info, statErr := os.Stat(local.Assets)
	state, stateErr := os.Stat(local.State)
	local.Sockets += "a"

	deep := prepare(local)
	if errors.Join(err, statErr, stateErr) != nil || info == nil || info.Mode().Perm() != 0o700 ||
		state == nil || state.Mode().Perm() != 0o700 || !errors.Is(deep, os.ErrInvalid) {
		t.Fatal(info, state, err, statErr, stateErr, deep)
	}
}

// A failed start that left files names the command that deletes them.
func TestCreateReportsFilesLeft(t *testing.T) {
	t.Parallel()

	var (
		local      vmprovider.Provider
		opts       workload.LocalOptions
		workloadID string
	)

	local.Assets = t.TempDir()

	// create would first ask for the free disk space on this computer.
	_, err := start(local, opts, nil,
		func(_ vmprovider.Provider, spec workload.WorkloadSpec) error {
			workloadID = spec.Labels[workloadLabel]

			return errors.Join(workload.ErrStopped, workload.ErrFilesLeft)
		})
	if !errors.Is(err, workload.ErrStopped) ||
		!strings.Contains(err.Error(), "'afakt workload delete --local "+workloadID+"'") {
		t.Fatalf("create: %v", err)
	}
}

func TestStartCopiesAllowPrivate(t *testing.T) {
	t.Parallel()

	target := netip.MustParseAddrPort("10.0.0.5:5432")

	var local vmprovider.Provider

	local.Assets = t.TempDir()

	for _, allowed := range [][]netip.AddrPort{nil, {target}} {
		var (
			opts workload.LocalOptions
			got  workload.WorkloadSpec
		)

		opts.AllowPrivate = allowed

		_, err := start(
			local,
			opts,
			nil,
			func(_ vmprovider.Provider, spec workload.WorkloadSpec) error {
				got = spec

				return nil
			},
		)

		if err != nil || !slices.Equal(got.AllowPrivate, allowed) {
			t.Fatalf("allowed=%v: spec=%v err=%v", allowed, got.AllowPrivate, err)
		}
	}
}

// A profile needs a usable link.sock, and create checks that before it makes
// a folder or looks for the supervisor.
func TestCreateRefusesLink(t *testing.T) {
	t.Setenv("AFAKT_CONFIG", os.DevNull)

	opts := workload.LocalOptions{Image: "", LLMProfile: "claude-code:try"}

	for _, assets := range []string{"relative", "/" + strings.Repeat("a", 100)} {
		t.Setenv("AFAKT_STORAGE_ASSETS", assets)

		_, err := (Workloads{}).Create(t.Context(), opts, nil, io.Discard)
		checkBadAssetsLink(t, assets, err)
	}

	assets := shortFolder(t)
	t.Setenv("AFAKT_STORAGE_ASSETS", assets)

	_, err := (Workloads{}).Create(t.Context(), opts, nil, io.Discard)
	if fault, ok := faults.Of(err); !ok || fault != faults.ModelSocketMissing {
		t.Errorf("without a server: %v", err)
	}

	made, err := os.ReadDir(assets)
	if err != nil || len(made) != 0 {
		t.Errorf("create made %v: %v", made, err)
	}
}

func checkBadAssetsLink(t *testing.T, assets string, err error) {
	t.Helper()

	if err == nil || !errors.Is(err, os.ErrInvalid) {
		t.Errorf("%s: %v", assets, err)

		return
	}

	if !strings.HasPrefix(assets, "/") {
		if !strings.Contains(err.Error(), "an LLM profile needs an absolute AFAKT_STORAGE_ASSETS") {
			t.Errorf("%s: unexpected error %q", assets, err)
		}

		return
	}

	path := filepath.Join(assets, "run", "link.sock")
	for _, want := range []string{
		path, "bytes", "limit", "AFAKT_STORAGE_ASSETS", "HOME",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %q missing %q", assets, err, want)
		}
	}
}

func TestCreateRefusesBadImage(t *testing.T) {
	t.Parallel()

	_, err := resolveImage("user:hunter2@example.invalid/repo:tag", t.TempDir())
	if !errors.Is(err, os.ErrInvalid) || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A command that can't be launched never started, and nobody knows a status.
func TestRunMainNotStarted(t *testing.T) {
	t.Parallel()

	var opts workload.LocalOptions

	_, code, err := (Workloads{}).
		RunMain(t.Context(), opts, []string{"\xff"}, io.Discard, io.Discard)
	if code != app.UnknownStatus || !errors.Is(err, workload.ErrNotStarted) ||
		!errors.Is(err, os.ErrInvalid) {
		t.Fatal(code, err)
	}
}

// shortFolder is for a socket: t.TempDir is too long for its address under Bazel.
func shortFolder(t *testing.T) string {
	t.Helper()

	assets, err := os.MkdirTemp("/tmp", "held") //nolint:usetesting // See above.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(assets) })

	return assets
}

const privateHost, privateRepo, latest = "ghcr.io", "tbhb-dev/afakt-workload-agents", "latest"

// privateSite stands for GitHub's registry, with the private image for this computer.
// In the end, only the registry itself may have seen credentials.
func privateSite(t *testing.T) *vmimagetest.Private {
	t.Helper()

	registry := vmimagetest.New(t)
	registry.Image(t, privateRepo, runtime.GOARCH)

	site := &vmimagetest.Private{
		Registry: registry, Host: privateHost, SignIn: "tbhb-agent:hunter2",
		Realm: "https://" + privateHost + "/token", Fail: nil,
	}

	t.Cleanup(func() {
		for host, signedIn := range site.Asked() {
			if signedIn != (host == privateHost) {
				t.Errorf("%s got credentials: %t", host, signedIn)
			}
		}
	})

	return site
}

// Each pull checks the signature, while the cleanup of the cache has to wait. Only the
// first one downloads.
func TestPullImage(t *testing.T) {
	temporary, cache := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temporary)

	site := privateSite(t)
	manifest, layer := site.Registry.Image(t, privateRepo, runtime.GOARCH)
	index := site.Registry.Tagged(privateRepo, latest)

	var checked []string

	puller := imagePull{transport: site, verify: func(
		_ context.Context, digest string, bundles [][]byte, trustDir string,
	) error {
		checked = append(checked, digest+" "+string(bytes.Join(bundles, nil)))

		_, err := host.New().TryLock(filepath.Join(cache, "lock"), files.Exclusive)
		if !errors.Is(err, files.ErrLocked) || trustDir != filepath.Join(cache, "sigstore") {
			t.Errorf("%s, and the cache's lock: %v", trustDir, err)
		}

		return nil
	}}

	site.Registry.Sign(t, index, []byte("index"))
	site.Registry.Sign(t, manifest, []byte("manifest"))

	one, all := manifest.Digest.String(), index.Digest.String()
	token := port.NewSecretValue([]byte("hunter2"))

	for reference, want := range map[string]string{
		latest: all + " index", all: all + " index", one: one + " manifest",
	} {
		checked = nil

		digest, err := puller.pull(t.Context(), token, cache, reference)
		if err != nil || !slices.Equal(checked, []string{want}) ||
			!strings.HasPrefix(want, digest+" ") {
			t.Errorf("%s: %s, checked %q, %v", reference, digest, checked, err)
		}
	}

	loads := slices.DeleteFunc(site.Registry.Downloads(), func(digest string) bool {
		return digest != layer.Digest.String()
	})
	left, err := os.ReadDir(temporary)

	if len(loads) != 1 || len(left) != 0 || err != nil {
		t.Errorf("%d downloads of the layer, and %v left: %v", len(loads), left, err)
	}
}

// Nothing stands in for the check of the signature here. An image without a good one
// fails, and no part of it arrives.
func TestPullImageUnsigned(t *testing.T) {
	t.Parallel()

	for title, test := range map[string]struct {
		reference string
		gone      bool // The registry lists a signature, and answers 404 for it.
		want      string
	}{
		"unsigned":       {reference: latest, gone: false, want: "image-not-signed"},
		"lost signature": {reference: latest, gone: true, want: "image-not-signed"},
		"no such image":  {reference: "v9", gone: false, want: "image-not-found"},
	} {
		cache, site := t.TempDir(), privateSite(t)

		if test.gone {
			index := site.Registry.Tagged(privateRepo, latest)
			lost := site.Registry.Sign(t, index, []byte("lost")).Digest.String()
			site.Fail = func(req *http.Request) int {
				if strings.HasSuffix(req.URL.Path, lost) {
					return http.StatusNotFound
				}

				return 0
			}
		}

		token := port.NewSecretValue([]byte("hunter2"))

		_, err := imagePull{transport: site, verify: nil}.pull(
			t.Context(), token, cache, test.reference,
		)
		if err == nil || err.Error() != test.want {
			t.Errorf("%s: %v, want %s", title, err, test.want)
		}

		parts, err := filepath.Glob(filepath.Join(cache, "[bp]*", "*")) // blobs, partial
		if err != nil || len(parts) != 0 {
			t.Errorf("%s: the cache has %v: %v", title, parts, err)
		}
	}
}

// A failure is all in fixed words, so the whole text is compared.
func TestPullImageFailure(t *testing.T) {
	t.Parallel()

	const (
		unsigned, pull = "image-not-signed", "image-pull-failed: "
		damaged        = pull + "the transfer was interrupted or damaged"
		other          = pull + "the registry or the download failed"
	)

	site := privateSite(t)
	home := site.Realm
	full := &fs.PathError{Op: "write", Path: "hunter2", Err: syscall.ENOSPC}
	locked := &fs.PathError{Op: "open", Path: "hunter2", Err: fs.ErrPermission}

	//nolint:exhaustruct_v5 // A case names only what it changes.
	for title, test := range map[string]struct {
		realm, token, reference string
		status                  int
		check                   error // What the check of the signature says.
		want                    string
	}{
		"wrong token":   {token: "hunter3", want: "image-token-refused"},
		"no access":     {status: http.StatusForbidden, want: "image-token-refused"},
		"no such tag":   {reference: "v9", want: "image-not-found"},
		"outage":        {status: http.StatusInternalServerError, want: other},
		"other port":    {realm: "https://ghcr.io:8443/token", want: pull + registryhttp.ErrOrigin.Error()},
		"bad signature": {check: releasebundle.ErrSignature, want: unsigned},
		"many":          {check: vmimage.ErrTooManySignatures, want: unsigned},
		"no root": {
			check: fmt.Errorf("%w: %w", releasebundle.ErrTrustedRoot, full),
			want:  pull + "Sigstore's trusted root can't be loaded",
		},
		"silent":    {check: faults.ErrSilent, want: damaged},
		"damaged":   {check: vmimage.ErrMismatch, want: damaged},
		"disk full": {check: full, want: pull + "the disk is full"},
		"no cache":  {check: locked, want: pull + "the cache can't be used"},
		"unknown":   {check: net.ErrClosed, want: other},
	} {
		cache := t.TempDir()

		// The client's pauses between its attempts take no time in the bubble.
		synctest.Test(t, func(t *testing.T) {
			site.Realm = cmp.Or(test.realm, home)
			site.Fail = func(*http.Request) int { return test.status }

			_, err := imagePull{transport: site, verify: func(
				context.Context, string, [][]byte, string,
			) error {
				return test.check
			}}.pull(t.Context(), port.NewSecretValue([]byte(cmp.Or(test.token, "hunter2"))),
				cache, cmp.Or(test.reference, latest))
			if err == nil || err.Error() != test.want {
				t.Errorf("%s: %v, want %s", title, err, test.want)
			}
		})
	}
}

// A check that a cancel interrupts gives no digest, and the pull ends as canceled.
func TestPullImageEnded(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	digest, err := imagePull{transport: privateSite(t), verify: func(
		context.Context, string, [][]byte, string,
	) error {
		cancel()

		return releasebundle.ErrSignature
	}}.pull(ctx, port.NewSecretValue([]byte("hunter2")), t.TempDir(), latest)
	if digest != "" || !errors.Is(err, context.Canceled) {
		t.Errorf("ended: %q, %v", digest, err)
	}
}

// The terminal isn't raw while the run prepares the workload, so Ctrl-C is a signal,
// which cancels the command's context. The configuration comes from a FIFO, which
// holds up the run until the test ends it.
func TestRunInterruptedBoot(t *testing.T) {
	dir := shortFolder(t)
	config := filepath.Join(dir, "config.toml")
	t.Setenv("HOME", dir)
	t.Setenv("AFAKT_CONFIG", config)

	master, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _, _ = master.Close(), terminal.Close() }()

	before, err := term.GetState(int(terminal.Fd()))
	if errors.Join(err, unix.Mkfifo(config, 0o600)) != nil {
		t.Fatal(err)
	}

	var opts workload.LocalRun

	opts.Command, opts.Streams = []string{"sh"}, workload.Streams{Input: true, Terminal: "xterm"}
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)

	go func() {
		_, runErr := Workloads{}.Run(ctx, opts, terminal, io.Discard, io.Discard)
		ended <- runErr
	}()

	//nolint:gosec // The test's own FIFO. The open returns once the run reads it.
	writer, err := os.OpenFile(config, os.O_WRONLY, 0)
	booting, stateErr := term.GetState(int(terminal.Fd()))

	cancel()

	if errors.Join(err, stateErr) != nil || !reflect.DeepEqual(before, booting) {
		t.Fatalf("terminal while booting: %v, %v", err, stateErr)
	}

	err = writer.Close()
	runErr := <-ended

	if err != nil || !strings.Contains(fmt.Sprint(runErr), notStarted) {
		t.Fatalf("run ended with %v: %v", runErr, err)
	}
}

func TestStartImageDigest(t *testing.T) {
	t.Parallel()

	ref, got := workload.PrivateImage+"@sha256:"+strings.Repeat("a", 64), ""

	var prov vmprovider.Provider

	prov.Assets = t.TempDir()
	capture := func(_ vmprovider.Provider, spec workload.WorkloadSpec) error {
		got = spec.ImageRef

		return nil
	}
	_, err := start(prov, workload.LocalOptions{Image: ref}, []string{trueCommand}, capture)

	if err != nil || got != ref {
		t.Fatalf("started %q (err %v), want %q", got, err, ref)
	}
}

// A command that can't get to the guest ends a create with a repository before it
// makes a folder or reads the repository.
func TestCreateWithRepositoryRefusesCommand(t *testing.T) {
	assets := filepath.Join(t.TempDir(), "assets")
	t.Setenv("AFAKT_STORAGE_ASSETS", assets)

	var (
		opts   workload.LocalOptions
		stderr bytes.Buffer
	)

	opts.Repository = filepath.Join(assets, "missing")

	workloadID, err := (Workloads{}).
		Create(t.Context(), opts, []string{"\xff"}, &stderr)
	_, statErr := os.Stat(assets)

	if workloadID != "" || !errors.Is(err, os.ErrInvalid) || stderr.Len() != 0 ||
		!errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("got %q, %v, %q, and the folder: %v", workloadID, err, &stderr, statErr)
	}
}
