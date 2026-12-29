// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload_test

import (
	"bytes"
	"context"
	"crypto/sha256"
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

	workloads, _ := localworkload.New(os.LookupEnv, nil, nil)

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
	_, here := localworkload.New(env.lookup, nil, nil)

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

// A later caller of New doesn't change the settings of an earlier one.
func TestSeparateSettings(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

	_, here := localworkload.New(newEnvironment("/ours").lookup, nil, nil)
	_, _ = localworkload.New(newEnvironment("/theirs").lookup, nil, nil)

	found, err := here.Folders(t.Context())
	if err != nil || found.State != "/ours/local" {
		t.Errorf("found %+v: %v", found, err)
	}
}

// A profile needs a usable link.sock, and create checks that before it makes
// a folder or looks for the supervisor.
func TestCreateRefusesLink(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

	env := newEnvironment("")
	opts := workload.LocalOptions{Image: "", LLMProfile: "claude-code:try"}
	workloads, _ := localworkload.New(env.lookup, nil, nil)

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

// checkNoHeldSlot wants no lock of a named worker's slot.
func checkNoHeldSlot(t *testing.T, here app.Slot) {
	t.Helper()

	slots, err := here.Held(t.Context())
	if err != nil || len(slots.Held) != 0 || slots.Unread != nil {
		t.Fatalf("slots %+v, %v", slots, err)
	}
}

// Each call goes to the workloads in the folder of this moment. This one has ended.
func TestLocalWiring(t *testing.T) {
	t.Parallel()
	skipUnavailable(t)

	assets := t.TempDir()
	workloads, here := localworkload.New(newEnvironment(assets).lookup, nil, nil)

	var provider vmprovider.Provider

	provider.State = filepath.Join(assets, "local")
	dir := provider.Folder("gone")
	spec := []byte(`{"Spec":{"Labels":{"afakt.workload":"gone"}}}`)

	err := errors.Join(
		os.MkdirAll(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "exited"), []byte("5"), 0o600),
		os.WriteFile(filepath.Join(dir, "spec"), spec, 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	checkNoHeldSlot(t, here)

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
		const want = "link.sock needs an absolute path for AFAKT_STORAGE_ASSETS"

		if !strings.Contains(err.Error(), want) {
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

// Without local workloads, the service says why, and reads no setting.
func TestUnsupported(t *testing.T) {
	t.Parallel()

	want := fmt.Sprint(programs.Driver{}.CheckWorkloads())
	if want == fmt.Sprint(nil) {
		t.Skip("local workloads work here")
	}

	workloads, _ := localworkload.New(func(name string) (string, bool) {
		t.Errorf("read %s", name)

		return "", false
	}, nil, nil)

	_, err := workloads.List(t.Context())
	if !strings.Contains(fmt.Sprint(err), want) {
		t.Errorf("list: %v", err)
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

	workloads, _ := localworkload.New(os.LookupEnv, nil, nil)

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

// TestRunMain runs main processes in real guests. The guest gets its input unchanged and
// nothing from the caller's environment, and a canceled run stops and removes its workload.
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

	workloads, _ := localworkload.New(os.LookupEnv, nil, nil)

	prompt := strings.Repeat("a prompt\n", 256<<10/len("a prompt\n"))
	same := fmt.Sprintf(`test "$(sha256sum)" = "%x  -"`, sha256.Sum256([]byte(prompt)))

	for script, want := range map[string]int{
		same + " && echo err >&2":          0,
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
			run,
			opts,
			nil,
			nil,
			[]string{"sh", "-c", script},
			strings.NewReader(prompt),
			stdout,
			&stderr,
		)
		_, gone := workloads.View(ctx, workloadID)

		if code != want || errors.Is(err, context.Canceled) != canceled ||
			(err == nil) == canceled || !errors.Is(gone, os.ErrNotExist) ||
			strings.Contains(stdout.String(), sentinel) ||
			!wantedErrors(stderr.String(), canceled) {
			t.Fatalf("%q: %d, %v, %v, %q, %q",
				script, code, err, gone, stdout.String(), stderr.String())
		}

		t.Log(script, workloadID, code, time.Since(began).Round(time.Millisecond))
	}
}

// wantedErrors says whether a run in TestRunMain left the right error output. The two outputs
// are streams of their own, so a canceled run can miss this one.
func wantedErrors(output string, canceled bool) bool {
	return output == "err\n" || canceled && output == ""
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

	workloads, _ := localworkload.New(os.LookupEnv, nil, nil)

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
