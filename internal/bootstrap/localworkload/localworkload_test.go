// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	programs "go.tbhb.dev/afakt/internal/driver/programs/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const askSupervisor = "AFAKT_TEST_ASK_SUPERVISOR"

// With the variable set, a copy of this test only looks for its supervisor. It
// never runs the tests again.
func TestMain(m *testing.M) {
	if _, ok := os.LookupEnv(askSupervisor); !ok {
		os.Exit(m.Run())
	}

	var opts workload.LocalOptions

	workloads, _ := localworkload.New(os.LookupEnv, nil)

	_, err := workloads.Create(context.Background(), opts, nil, io.Discard)
	if err != nil {
		_, _ = os.Stdout.WriteString(err.Error())
	}
}

func skipUnavailable(t *testing.T) {
	t.Helper()

	err := programs.Driver{}.CheckWorkloads()
	if err != nil {
		t.Skip(err)
	}
}

const homeEnv, assetsEnv = "HOME", "AFAKT_STORAGE_ASSETS"

// environment is what a test sets instead of the variables of its process.
type environment map[string]string

// newEnvironment has a home folder, and this folder for the assets.
func newEnvironment(assets string) environment {
	return environment{homeEnv: "/Users/u", "XDG_RUNTIME_DIR": "/tmp", assetsEnv: assets}
}

func (e environment) lookup(name string) (string, bool) {
	value, ok := e[name]

	return value, ok
}

// The command is a link through another one, and no supervisor is beside it. So
// create fails before it makes a folder.
func TestMissingSupervisorOfInstalledVersion(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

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

// The folders come from the settings of the moment, and each has a place of its own. A
// socket fits into the one for sockets, even for a long name.
func TestFolders(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

	file := filepath.Join(t.TempDir(), "config.toml")
	env := newEnvironment("")
	env[homeEnv], env["AFAKT_CONFIG"] = "/Users/"+strings.Repeat("u", 31), file
	_, here := localworkload.New(env.lookup, nil)

	err := os.WriteFile(file, nil, 0o600)
	found, load := here.Folders(t.Context())
	paths := []string{found.Assets, found.State, found.Logs, found.Cache, found.Runtime}

	var provider vmprovider.Provider

	provider.Sockets = found.Runtime

	if errors.Join(err, load, provider.CheckControlPath()) != nil ||
		slices.ContainsFunc(paths, func(path string) bool { return !filepath.IsAbs(path) }) ||
		found.State == found.Logs {
		t.Fatal(found, err, load)
	}

	env["TMPDIR"] = "/ignored"

	err = os.WriteFile(file, []byte("[storage]\nassets='/custom'"), 0o600)
	alt, load := here.Folders(t.Context())

	if errors.Join(err, load) != nil || alt.Assets != "/custom" || alt.Runtime != found.Runtime ||
		alt.Cache != found.Cache {
		t.Fatal(alt, err, load)
	}
}

// The operator's own folder for the assets has the state too, and no logs.
func TestAssetsOverride(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

	env := newEnvironment("/assets")
	workloads, here := localworkload.New(env.lookup, nil)

	var opts workload.LocalOptions

	found, err := here.Folders(t.Context())
	// No supervisor is beside this test, so create fails before it makes a folder.
	_, missing := workloads.Create(t.Context(), opts, nil, io.Discard)

	if err != nil || missing == nil || found.State != "/assets/local" || found.Logs != "" {
		t.Fatal(found, err, missing)
	}

	for _, home := range []string{"", "relative"} {
		env[homeEnv] = home

		_, err = here.Folders(t.Context())
		if !errors.Is(err, os.ErrInvalid) || !strings.Contains(fmt.Sprint(err), homeEnv) {
			t.Fatal(home, err)
		}
	}
}

// What two callers of New set doesn't mix.
func TestSeparateSettings(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

	_, here := localworkload.New(newEnvironment("/ours").lookup, nil)
	_, there := localworkload.New(newEnvironment("/theirs").lookup, nil)

	for want, host := range map[string]local.Host{"/ours/local": here, "/theirs/local": there} {
		found, err := host.Folders(t.Context())
		if err != nil || found.State != want {
			t.Errorf("found %+v, want %s: %v", found, want, err)
		}
	}
}

// A profile needs a usable link.sock, and create checks that before it makes
// a folder or looks for the supervisor.
func TestCreateRefusesLink(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

	env := newEnvironment("")
	opts := workload.LocalOptions{Image: "", LLMProfile: "claude-code:try"}
	workloads, _ := localworkload.New(env.lookup, nil)

	for _, assets := range []string{"relative", "/" + strings.Repeat("a", 100)} {
		env[assetsEnv] = assets

		_, err := workloads.Create(t.Context(), opts, nil, io.Discard)
		checkBadAssetsLink(t, assets, err)
	}

	assets := shortFolder(t)
	env[assetsEnv] = assets

	_, err := workloads.Create(t.Context(), opts, nil, io.Discard)
	if fault, ok := faults.Of(err); !ok || fault != faults.ModelSocketMissing {
		t.Errorf("without a server: %v", err)
	}

	made, err := os.ReadDir(assets)
	if err != nil || len(made) != 0 {
		t.Errorf("create made %v: %v", made, err)
	}
}

// Each call goes to the workloads in the folder of this moment. This one has ended.
func TestLocalWiring(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

	assets := t.TempDir()
	workloads, here := localworkload.New(newEnvironment(assets).lookup, nil)

	var provider vmprovider.Provider

	provider.State = filepath.Join(assets, "local")
	dir := provider.Folder("gone")
	spec := []byte(`{"Spec":{"Labels":{"afakt.workload":"gone"}}}`)

	err := errors.Join(
		os.MkdirAll(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "exited"), []byte("5"), 0o600),
		os.WriteFile(filepath.Join(dir, "spec"), spec, 0o600),
		here.Wait(t.Context(), t.Logf, "alpha"),
	)
	if err != nil {
		t.Fatal(err)
	}

	found, listed := workloads.List(t.Context())
	view, viewed := workloads.View(t.Context(), "gone")

	if errors.Join(listed, viewed) != nil || len(found) != 1 || found[0].ID != "gone" ||
		view.Folder != dir {
		t.Errorf("found %+v, %v, and %+v, %v", found, listed, view, viewed)
	}

	args := []string{"true"}
	_, executed := workloads.Exec(t.Context(), "gone", args, nil, io.Discard, io.Discard)
	_, opened := workloads.Shell(t.Context(), "gone", "", nil, io.Discard, io.Discard)

	for call, err := range map[string]error{"exec": executed, "shell": opened} {
		if !errors.Is(err, workload.ErrStopped) {
			t.Errorf("%s: %v", call, err)
		}
	}

	err = workloads.Delete(t.Context(), "gone")
	_, left := os.Stat(dir)

	if err != nil || !errors.Is(left, os.ErrNotExist) {
		t.Errorf("delete: %v, %v", err, left)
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
		path, "bytes", "limit", assetsEnv, homeEnv,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %q missing %q", assets, err, want)
		}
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

// Without local workloads, each call says why at once. It reads no setting, and a bad
// command makes no difference.
func TestUnsupported(t *testing.T) {
	t.Parallel()

	want := fmt.Sprint(programs.Driver{}.CheckWorkloads())
	if want == fmt.Sprint(nil) {
		t.Skip("local workloads work here")
	}

	var (
		opts workload.LocalOptions
		run  workload.LocalRun
	)

	workloads, here := localworkload.New(func(name string) (string, bool) {
		t.Errorf("read %s", name)

		return "", false
	}, nil)
	bad := []string{"\xff"}
	run.Command = bad

	_, created := workloads.Create(t.Context(), opts, bad, io.Discard)
	_, ran := workloads.Run(t.Context(), run, nil, io.Discard, io.Discard)
	workloadID, code, headless := workloads.RunMain(t.Context(), opts, bad, io.Discard, io.Discard)
	_, executed := workloads.Exec(t.Context(), "example", bad, nil, io.Discard, io.Discard)
	_, opened := workloads.Shell(t.Context(), "example", "", nil, io.Discard, io.Discard)
	_, listed := workloads.List(t.Context())
	_, viewed := workloads.View(t.Context(), "example")
	deleted := workloads.Delete(t.Context(), "example")
	waited := here.Wait(t.Context(), t.Logf, "example")

	for call, err := range map[string]error{
		"create": created, "run": ran, "the worker's run": headless, "exec": executed,
		"shell": opened, "list": listed, "view": viewed, "delete": deleted, "wait": waited,
	} {
		if !strings.Contains(fmt.Sprint(err), want) {
			t.Errorf("%s: %v", call, err)
		}
	}

	if workloadID != "" || code != app.UnknownStatus ||
		!errors.Is(headless, workload.ErrNotStarted) {
		t.Errorf("the worker's run: %q, %d, %v", workloadID, code, headless)
	}
}

// TestLocalControlKey boots a real guest. Exec and Delete each find the live
// supervisor again and must recover its control key from the boot record.
func TestLocalControlKey(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	t.Setenv(assetsEnv, assets)
	vmprovidertest.InstallSupervisor(t, assets)

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	var opts workload.LocalOptions

	workloads, _ := localworkload.New(os.LookupEnv, nil)

	workloadID, err := workloads.Create(ctx, opts, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	deleted := false

	defer func() {
		if !deleted {
			_ = workloads.Delete(context.Background(), workloadID)
		}
	}()

	key := vmprovidertest.BootKey(t, assets)

	requireExec(ctx, t, workloads, workloadID)

	if !bytes.Equal(key, vmprovidertest.BootKey(t, assets)) {
		t.Fatal("finding the workload changed its control key")
	}

	err = workloads.Delete(ctx, workloadID)
	if err != nil {
		t.Fatal(err)
	}

	deleted = true

	left, err := os.ReadDir(filepath.Join(assets, "local"))
	if err != nil || len(left) != 0 {
		t.Fatalf("leftover state: %v, %v", left, err)
	}

	t.Log("created", workloadID, "found it twice with its", len(key), "byte key, deleted it")
}

// TestRunMain runs main processes in real guests. The guest gets nothing from the
// caller's environment, and a canceled run stops and removes its workload.
func TestRunMain(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	const sentinel = "synthetic-credential-sentinel"

	t.Setenv(assetsEnv, assets)
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", sentinel)
	vmprovidertest.InstallSupervisor(t, assets)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	var opts workload.LocalOptions

	workloads, _ := localworkload.New(os.LookupEnv, nil)

	for script, want := range map[string]int{
		"env; echo err >&2; exit 7":        7,
		"echo err >&2; echo up; sleep 300": app.UnknownStatus, // Canceled at its first output.
	} {
		run, stop := context.WithCancel(ctx)
		defer stop()

		var stderr bytes.Buffer

		canceled := want == app.UnknownStatus
		stdout := &vmprovidertest.Writes{Buffer: bytes.Buffer{}, Seen: func() {
			if canceled {
				stop()
			}
		}}
		began := time.Now()
		workloadID, code, err := workloads.RunMain(
			run, opts, []string{"sh", "-c", script}, stdout, &stderr,
		)
		_, gone := workloads.View(ctx, workloadID)

		if code != want || errors.Is(err, context.Canceled) != canceled ||
			(err == nil) == canceled || !errors.Is(gone, os.ErrNotExist) ||
			strings.Contains(stdout.String(), sentinel) || stderr.String() != "err\n" {
			t.Fatalf("%q: %d, %v, %v, %q, %q",
				script, code, err, gone, stdout.String(), stderr.String())
		}

		t.Log(script, workloadID, code, time.Since(began).Round(time.Millisecond))
	}
}

// TestPinnedImage boots the VM image that this build is pinned to, from an empty
// home folder like that of a new user.
func TestPinnedImage(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires a signed supervisor and the network")
	}

	vmprovidertest.InstallSupervisor(t, assets)
	t.Setenv(homeEnv, t.TempDir())
	t.Setenv(assetsEnv, "")

	file := filepath.Join(t.TempDir(), "config.toml")
	t.Setenv("AFAKT_CONFIG", file)

	err := os.WriteFile(file, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	var (
		run            workload.LocalRun
		stdout, stderr bytes.Buffer
	)

	workloads, _ := localworkload.New(os.LookupEnv, nil)

	defer func() {
		// Run names the workload first, also when it fails later.
		workloadID, _, _ := strings.Cut(stderr.String(), "\n")

		err := workloads.Delete(context.Background(), workloadID)
		if err != nil {
			t.Errorf("delete %q: %v", workloadID, err)
		}
	}()

	run.Command = strings.Fields("echo booted")

	code, err := workloads.Run(ctx, run, nil, &stdout, &stderr)
	if err != nil || code != 0 || stdout.String() != "booted\n" {
		t.Fatalf("run: %d, %v, %q, %q", code, err, stdout.String(), stderr.String())
	}

	view, err := workloads.View(ctx, strings.TrimSpace(stderr.String()))
	if err != nil ||
		!strings.HasPrefix(view.VMImage, "ghcr.io/tbhb-dev/afakt-vm-base-arm64@sha256:") {
		t.Fatalf("view: %+v, %v", view, err)
	}

	t.Log("booted", view.VMImage)
}

func requireExec(
	ctx context.Context, t *testing.T, workloads app.Service, workloadID string,
) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	// The workspace belongs to the user that runs commands.
	command := []string{"sh", "-c", "touch /workspace/mine && echo found"}

	code, err := workloads.Exec(ctx, workloadID, command, nil, &stdout, &stderr)
	if err != nil || code != 0 || stdout.String() != "found\n" {
		t.Fatalf("exec: %d, %v, %q, %q", code, err, stdout.String(), stderr.String())
	}
}
