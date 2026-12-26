// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Test the private workload matching predicate.

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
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
	"testing/iotest"
	"testing/synctest"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const askSupervisor = "AFAKT_TEST_ASK_SUPERVISOR"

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

	//nolint:gosec // A program has to be executable.
	err := errors.Join(rootErr, selfErr, readErr,
		os.MkdirAll(version, 0o700), os.Mkdir(filepath.Dir(command), 0o700),
		os.WriteFile(filepath.Join(version, "afakt"), program, 0o700),
		os.Symlink(version, filepath.Join(root, "current")),
		os.Symlink(filepath.Join(root, "current", "afakt"), command))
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
	t.Setenv("XDG_STATE_HOME", "/ignored")
	t.Setenv("AFAKT_STORAGE_ASSETS", "")
	file := filepath.Join(t.TempDir(), "config.toml")
	t.Setenv("AFAKT_CONFIG", file)

	err := os.WriteFile(file, nil, 0o600)
	mac, load := provider(t.Context())
	lib := os.Getenv("HOME") + "/Library/"
	data := lib + "Application Support/dev.afakt"

	got := [...]string{mac.Assets, mac.State, mac.Logs, mac.Cache}
	want := [...]string{data, data + "/state", lib + "Logs/dev.afakt", lib + "Caches/dev.afakt"}

	if errors.Join(err, load, mac.CheckControlPath()) != nil || mac.Sockets == "" || got != want {
		t.Fatal(mac, err, load)
	}

	t.Setenv("TMPDIR", "/ignored")

	err = os.WriteFile(file, []byte("[storage]\nassets='/custom'"), 0o600)
	alt, load := provider(t.Context())

	if errors.Join(err, load) != nil || alt.Assets != "/custom" || alt.Sockets != mac.Sockets ||
		alt.Cache != mac.Cache {
		t.Fatal(alt, err, load)
	}
}

func TestAssetsOverride(t *testing.T) {
	t.Setenv("AFAKT_STORAGE_ASSETS", "/assets")

	local, err := provider(t.Context())
	// No supervisor is beside this test, so create fails before it makes a folder.
	_, missing := create(t.Context(), workload.LocalOptions{Image: ""}, nil, nil)
	if err != nil || missing == nil || local.State != "/assets/local" {
		t.Fatal(local, err)
	}

	for _, home := range []string{"", "relative"} {
		t.Setenv("HOME", home)

		_, err = provider(t.Context())
		if !errors.Is(err, os.ErrInvalid) || !strings.Contains(err.Error(), "HOME") {
			t.Fatal(home, err)
		}
	}
}

// An assets folder of the operator's own has a cache folder and no log folder.
func checkOwnAssets(t *testing.T) {
	t.Helper()

	own, load := provider(t.Context())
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

func TestUnknownWorkload(t *testing.T) {
	t.Setenv("AFAKT_STORAGE_ASSETS", t.TempDir())

	err := (Workloads{}).Delete(t.Context(), "missing")
	if err == nil || !strings.Contains(err.Error(), `no such local workload "missing"`) {
		t.Fatalf("unexpected error: %v", err)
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

	// create would first ask for the free space of this Mac.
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
		data, marshalErr := json.Marshal(got)

		if err != nil || marshalErr != nil || !slices.Equal(got.AllowPrivate, allowed) ||
			strings.Contains(string(data), `"allow_private"`) != (len(allowed) > 0) {
			t.Fatalf("allowed=%v: spec=%v json=%s err=%v %v",
				allowed, got.AllowPrivate, data, err, marshalErr)
		}
	}
}

func TestCreateRefusesCommand(t *testing.T) {
	t.Parallel()

	var opts workload.LocalOptions

	// JSON would alter the first, and the second doesn't fit in a guest request.
	for _, arg := range []string{"\xff", strings.Repeat("a", 32<<10)} {
		_, err := (Workloads{}).Create(t.Context(), opts, []string{"echo", arg}, io.Discard)
		if !errors.Is(err, os.ErrInvalid) || strings.Contains(err.Error(), arg) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

// A profile needs a usable link.sock, and create checks that before it makes
// a folder or looks for the supervisor.
func TestCreateRefusesLink(t *testing.T) {
	t.Setenv("AFAKT_CONFIG", os.DevNull)

	opts := workload.LocalOptions{Image: "", LLMProfile: "claude-code:try"}

	for _, assets := range []string{"relative", "/" + strings.Repeat("a", 90)} {
		t.Setenv("AFAKT_STORAGE_ASSETS", assets)

		_, err := (Workloads{}).Create(t.Context(), opts, nil, io.Discard)
		checkBadAssetsLink(t, assets, err)
	}

	for name, setup := range map[string]func(t *testing.T, run string) error{
		"no run folder": func(*testing.T, string) error { return nil },
		"no socket":     func(_ *testing.T, run string) error { return os.Mkdir(run, 0o700) },
		"normal file": func(_ *testing.T, run string) error {
			return errors.Join(os.Mkdir(run, 0o700),
				os.WriteFile(filepath.Join(run, "link.sock"), nil, 0o600))
		},
		"open run folder": func(t *testing.T, run string) error {
			t.Helper()

			return errors.Join(os.Mkdir(run, 0o700), listenLink(t, run),
				os.Chmod(run, 0o755)) //nolint:gosec // The folder has to be open to others.
		},
		"stale socket": staleLinkSocket,
	} {
		t.Run(name, func(t *testing.T) {
			assets := shortFolder(t)
			t.Setenv("AFAKT_STORAGE_ASSETS", assets)
			checkRefusedLink(t, assets, opts, setup)
		})
	}

	run := filepath.Join(shortFolder(t), "run")

	err := errors.Join(os.Mkdir(run, 0o700), listenLink(t, run))
	if err != nil {
		t.Fatal(err)
	}

	err = checkLink(t.Context(), filepath.Join(run, "link.sock"))
	if err != nil {
		t.Errorf("valid socket: %v", err)
	}
}

func checkRefusedLink(
	t *testing.T, assets string, opts workload.LocalOptions,
	setup func(t *testing.T, run string) error,
) {
	t.Helper()

	run := filepath.Join(assets, "run")

	err := setup(t, run)
	if err != nil {
		t.Fatal(err)
	}

	_, err = (Workloads{}).Create(t.Context(), opts, nil, io.Discard)
	if fault, ok := faults.Of(err); !ok || fault != faults.ModelSocketMissing {
		t.Errorf("%s: %v", t.Name(), err)
	}

	for _, sub := range []string{"state", "local"} {
		_, statErr := os.Stat(filepath.Join(assets, sub))
		if !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("%s: %s folder error %v", t.Name(), sub, statErr)
		}
	}
}

func checkBadAssetsLink(t *testing.T, assets string, err error) {
	t.Helper()

	if err == nil || !errors.Is(err, os.ErrInvalid) {
		t.Errorf("%s: %v", assets, err)

		return
	}

	if !strings.HasPrefix(assets, "/") {
		return
	}

	path := filepath.Join(assets, "run", "link.sock")
	for _, want := range []string{
		path, "105 bytes", "103-byte limit", "AFAKT_STORAGE_ASSETS", "HOME",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %q missing %q", assets, err, want)
		}
	}
}

func staleLinkSocket(_ *testing.T, run string) error {
	err := os.Mkdir(run, 0o700)
	if err != nil {
		return errors.Join(err)
	}

	listener, err := net.ListenUnix("unix", &net.UnixAddr{
		Name: filepath.Join(run, "link.sock"), Net: "unix",
	})
	if err != nil {
		return errors.Join(err)
	}

	listener.SetUnlinkOnClose(false)

	return errors.Join(listener.Close())
}

func listenLink(t *testing.T, run string) error {
	t.Helper()

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), "unix", filepath.Join(run, "link.sock"))
	if err != nil {
		return errors.Join(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return nil
}

func TestCreateRefusesBadImage(t *testing.T) {
	t.Parallel()

	_, err := resolveImage("user:hunter2@example.invalid/repo:tag", t.TempDir())
	if !errors.Is(err, os.ErrInvalid) || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestLocalControlKey boots a real guest. Exec and Delete each find the live
// supervisor again and must recover its control key from the boot record.
func TestLocalControlKey(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	t.Setenv("AFAKT_STORAGE_ASSETS", assets)
	installSupervisor(t, assets)

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	var (
		workloads Workloads
		opts      workload.LocalOptions
	)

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

	key := bootKey(t, assets)

	requireExec(ctx, t, workloadID)

	if !bytes.Equal(key, bootKey(t, assets)) {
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

// A command that can't be launched never started, and nobody knows a status.
func TestRunMainNotStarted(t *testing.T) {
	t.Parallel()

	var opts workload.LocalOptions

	_, code, err := (Workloads{}).
		RunMain(t.Context(), opts, []string{"\xff"}, io.Discard, io.Discard)
	if code != unknownStatus || !errors.Is(err, workload.ErrNotStarted) ||
		!errors.Is(err, os.ErrInvalid) {
		t.Fatal(code, err)
	}
}

// writes calls a function at each write, and keeps what was written.
type writes struct {
	bytes.Buffer

	seen func()
}

func (w *writes) Write(data []byte) (int, error) {
	defer w.seen()

	return w.Buffer.Write(data) //nolint:wrapcheck // A buffer doesn't fail.
}

// TestRunMain runs main processes in real guests. The guest gets nothing from the
// caller's environment, and a canceled run stops and removes its workload.
func TestRunMain(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	const sentinel = "synthetic-credential-sentinel"

	t.Setenv("AFAKT_STORAGE_ASSETS", assets)
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", sentinel)
	installSupervisor(t, assets)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	var opts workload.LocalOptions

	for script, want := range map[string]int{
		"env; echo err >&2; exit 7":        7,
		"echo err >&2; echo up; sleep 300": unknownStatus, // Canceled at its first output.
	} {
		run, stop := context.WithCancel(ctx)
		defer stop()

		var stderr bytes.Buffer

		canceled := want == unknownStatus
		stdout := &writes{Buffer: bytes.Buffer{}, seen: func() {
			if canceled {
				stop()
			}
		}}
		began := time.Now()
		workloadID, code, err := (Workloads{}).RunMain(
			run, opts, []string{"sh", "-c", script}, stdout, &stderr,
		)
		_, gone := (Workloads{}).View(ctx, workloadID)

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

	installSupervisor(t, assets)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AFAKT_STORAGE_ASSETS", "")

	file := filepath.Join(t.TempDir(), "config.toml")
	t.Setenv("AFAKT_CONFIG", file)

	err := os.WriteFile(file, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	var (
		workloads      Workloads
		run            workload.LocalRun
		stdout, stderr bytes.Buffer
	)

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

func requireExec(ctx context.Context, t *testing.T, workloadID string) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	// The workspace belongs to the user that runs commands.
	command := []string{"sh", "-c", "touch /workspace/mine && echo found"}

	code, err := (Workloads{}).Exec(ctx, workloadID, command, nil, &stdout, &stderr)
	if err != nil || code != 0 || stdout.String() != "found\n" {
		t.Fatalf("exec: %d, %v, %q, %q", code, err, stdout.String(), stderr.String())
	}
}

// The lifecycle runs the supervisor that sits beside the current executable.
func installSupervisor(t *testing.T, assets string) {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // Signed supervisor from the operator's test assets.
	binary, err := os.ReadFile(filepath.Join(assets, "afakt-workload"))
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(filepath.Dir(exe), "afakt-workload")

	//nolint:gosec // The supervisor must be executable.
	err = os.WriteFile(path, binary, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Remove(path) })
}

func bootKey(t *testing.T, assets string) []byte {
	t.Helper()

	records, err := filepath.Glob(filepath.Join(assets, "local", "*", "spec"))
	if err != nil || records == nil || len(records) != 1 {
		t.Errorf("expected one boot record: %v, %v", records, err)

		return nil
	}

	//nolint:gosec // The record is inside the test asset directory.
	info, err := os.Stat(records[0])
	if err != nil || info == nil || info.Mode().Perm() != 0o600 {
		t.Errorf("boot record is not private: %v, %v", info, err)

		return nil
	}

	//nolint:gosec // The record is inside the test asset directory.
	data, err := os.ReadFile(records[0])
	if err != nil {
		t.Fatal(err)
	}

	var record struct {
		Key []byte `json:"key"`
	}

	err = json.Unmarshal(data, &record)
	if err != nil || len(record.Key) != 32 {
		t.Fatalf("boot record has no control key: %d, %v", len(record.Key), err)
	}

	return record.Key
}

// A folder without a lock is a lost workload, unless it has an exit record: then
// its command has ended. No supervisor or helper is needed.
func TestLostWorkload(t *testing.T) {
	t.Setenv("AFAKT_STORAGE_ASSETS", t.TempDir())

	local, err := provider(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	dir := local.Folder("gone")

	err = errors.Join(
		os.MkdirAll(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "spec"),
			[]byte(`{"Spec":{"Labels":{"afakt.workload":"gone"}}}`), 0o600),
		os.WriteFile(filepath.Join(dir, "exited"), []byte("5"), 0o600),
		os.WriteFile(filepath.Join(dir, "supervisor.log"),
			[]byte("serve: the workload ended: the VM failed\n"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	why := explainKilled(t.Context(), "gone", killedStatus, errMemory)
	if !strings.Contains(fmt.Sprint(why), "status 5") {
		t.Fatal(why)
	}

	var workloads Workloads

	for _, want := range []string{
		"has ended with status 5",
		"is lost: its supervisor is gone: the workload ended: the VM failed: run '",
	} {
		_, err = workloads.Exec(t.Context(), "gone", []string{"true"}, nil, io.Discard, io.Discard)
		if !errors.Is(err, workload.ErrStopped) || !strings.Contains(err.Error(), want) {
			t.Fatalf("exec without %q: %v", want, err)
		}

		_ = os.Remove(filepath.Join(dir, "exited")) // The second pass has no record.
	}

	_, statErr := os.Stat(dir)

	err = errors.Join(statErr, workloads.Delete(t.Context(), "gone"))
	_, statErr = os.Stat(dir)

	if err != nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal(err, statErr)
	}
}

// While a process holds the owner lock, delete keeps the folder and says to try
// again. An exclusive lock is a supervisor's, which has no socket while it boots.
func TestHeldLock(t *testing.T) {
	for name, test := range map[string]struct {
		mode    int
		booting bool
	}{
		"supervisor": {unix.LOCK_EX, true},
		"reader":     {unix.LOCK_SH, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("AFAKT_STORAGE_ASSETS", t.TempDir())

			dir, _ := heldFolder(t, test.mode)

			var workloads Workloads

			if test.booting {
				_, err := workloads.Exec(
					t.Context(), "held", []string{"ls"}, nil, io.Discard, io.Discard,
				)
				if !errors.Is(err, errBooting) {
					t.Fatalf("exec: %v", err)
				}
			}

			err := workloads.Delete(t.Context(), "held")
			_, statErr := os.Stat(dir)

			if statErr != nil || err == nil ||
				!strings.Contains(err.Error(), "run the command again") {
				t.Fatalf("delete: %v, %v", err, statErr)
			}
		})
	}
}

// heldFolder makes the folder of the workload "held" and locks it in mode until
// the returned function runs.
func heldFolder(t *testing.T, mode int) (string, func()) {
	t.Helper()

	local, err := provider(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	dir := local.Folder("held")
	record := `{"Key":"` + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))) +
		`","Spec":{"Labels":{"afakt.workload":"held"}}}`

	err = errors.Join(
		os.MkdirAll(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "spec"), []byte(record), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // The owner lock is inside the test directory.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = lock.Close() })

	err = unix.Flock(int(lock.Fd()), mode|unix.LOCK_NB)
	if err != nil {
		t.Fatal(err)
	}

	return dir, func() { _ = unix.Flock(int(lock.Fd()), unix.LOCK_UN) }
}

func TestRunCleanupAfterKilled(t *testing.T) {
	t.Parallel()

	for _, removeErr := range []error{nil, workload.ErrFilesLeft, os.ErrPermission} {
		called := false
		code, err := finishRun(137, nil, true, false, func() error {
			called = true

			return deletion("demo", removeErr)
		})

		wantCode, wantErr := 137, errMemory
		if removeErr != nil {
			wantCode, wantErr = 0, removeErr
		}

		if !called || code != wantCode || !errors.Is(err, wantErr) {
			t.Errorf("cleanup %v: called %t, status %d, err %v", removeErr, called, code, err)
		}
	}

	code, err := finishRun(137, nil, false, true, nil)
	if code != 137 || err != nil {
		t.Errorf("killed after SIGTERM: status %d, error %v", code, err)
	}
}

// Safety: an interrupt that arrives as the guest answers the start is neither
// lost nor passed on twice.
func TestWaitAsGuestAnswers(t *testing.T) {
	t.Parallel()

	guest, _ := newExecGuest(t)
	reader, writer := io.Pipe()
	signals := make(chan os.Signal, 1)

	var command workload.Command

	command.Args = shellArgs(`trap "exit 3" INT; echo; while :; do sleep 0.05; done`)

	proc := mustProc(guest.Start(t.Context(), command, writer, io.Discard))

	defer func() { _ = proc.Signal(workload.Kill) }()

	code, _, err := wait(proc, func() error {
		_, _ = bufio.NewReader(reader).ReadString('\n') // The trap is set.

		signals <- os.Interrupt

		return nil
	}, nil, signals, termGrace)
	if err != nil || code != 3 || <-guest.sent != workload.Interrupt || len(guest.sent) != 0 {
		t.Fatal(code, err)
	}
}

// The first signal reaches a main process, and the second stops the wait, also if
// the guest never answers the start.
func TestWait(t *testing.T) {
	t.Parallel()

	guest, _ := newExecGuest(t)
	reader, writer := io.Pipe()
	signals := make(chan os.Signal, 2)

	go func() {
		lines := bufio.NewReader(reader)
		for range 2 {
			_, _ = lines.ReadString('\n')

			signals <- os.Interrupt
		}

		_, _ = io.Copy(io.Discard, lines)
	}()

	var command workload.Command

	command.Args = shellArgs(`trap echo INT; echo; while :; do sleep 0.05; done`)

	proc := mustProc(guest.Start(t.Context(), command, writer, io.Discard))

	defer func() { _ = proc.Signal(workload.Kill) }()

	_, _, err := wait(proc, func() error {
		<-t.Context().Done()

		return nil
	}, nil, signals, termGrace)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	guest, _ = newExecGuest(t)
	reader, writer = io.Pipe()
	command.Args = shellArgs(`trap "" TERM; echo; exec sleep 60`)

	proc = mustProc(guest.Start(t.Context(), command, writer, io.Discard))

	termSignals := make(chan os.Signal, 1)

	go func() { _, _ = bufio.NewReader(reader).ReadString('\n'); termSignals <- syscall.SIGTERM }()

	code, killed, err := wait(proc, func() error { return nil },
		nil, termSignals, 100*time.Millisecond)
	if err != nil || !killed || code != -1 || <-guest.sent != workload.Terminate ||
		<-guest.sent != workload.Kill {
		t.Fatalf("status %d, killed %t, error %v", code, killed, err)
	}
}

//nolint:ireturn // Guest.Start returns port.Process.
func mustProc(proc port.Process, err error) port.Process {
	if err != nil || proc == nil {
		panic(err)
	}

	return proc
}

// TestRunInput checks -i alone when a pipe closes before start, and on read error.
func TestRunInput(t *testing.T) {
	t.Parallel()

	pipeR, pipeW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pipeR.Close() })

	_, _ = io.WriteString(pipeW, "hello\n")
	_ = pipeW.Close()

	inR, inW := io.Pipe()
	//nolint:exhaustruct_v5 // Test double sets only used fields.
	proc := shellProcess{stdin: inW, wait: func() (workload.Exit, error) {
		data, readErr := io.ReadAll(inR)
		if readErr != nil || string(data) != "hello\n" {
			return workload.Exit{Code: 0}, fmt.Errorf("got %q: %w", data, readErr)
		}

		return workload.Exit{Code: 0}, nil
	}}

	code, _, err := wait(proc, func() error { return nil }, pipeR, nil, termGrace)
	if err != nil || code != 0 {
		t.Fatalf("code %d, err %v", code, err)
	}

	guest, _ := newExecGuest(t)
	//nolint:exhaustruct_v5 // Only Args is needed.
	started := mustProc(guest.Start(
		t.Context(), workload.Command{Args: []string{"sleep", "30"}}, io.Discard, io.Discard,
	))

	_, _, err = wait(
		started, func() error { return nil },
		iotest.ErrReader(io.ErrUnexpectedEOF), nil, termGrace,
	)
	if err == nil || !strings.Contains(err.Error(), "read standard input") ||
		<-guest.sent != workload.Kill {
		t.Fatalf("read error: %v", err)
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

// heldSocket is heldFolder with the control socket of a supervisor.
func heldSocket(t *testing.T) (string, net.Listener, func()) {
	t.Helper()

	dir, end := heldFolder(t, unix.LOCK_EX)

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "unix", filepath.Join(dir, "control"))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = listener.Close() })

	return dir, listener, end
}

// ignore takes each request without an answer, as a supervisor does whose guest
// is silent. It passes on the operation, and accepts a kill.
func ignore(t *testing.T, listener net.Listener, asked chan<- byte, end func()) {
	t.Helper()

	for conn, err := listener.Accept(); err == nil && conn != nil; conn, err = listener.Accept() {
		t.Cleanup(func() { _ = conn.Close() })

		request := make([]byte, 33) // The key and the operation.
		_, _ = io.ReadFull(conn, request)

		asked <- request[32]

		if request[32] == 'K' {
			_, _ = conn.Write(request[32:])

			end()
		}
	}
}

// exec and shell give up on a workload that takes their question and doesn't
// answer. They leave it running, and a delete still ends it.
func TestSilentWorkload(t *testing.T) {
	t.Setenv("AFAKT_STORAGE_ASSETS", shortFolder(t))

	_, listener, end := heldSocket(t)
	asked := make(chan byte, 8)

	go ignore(t, listener, asked, end)

	silent := Workloads{answerWait: 100 * time.Millisecond}
	args := []string{"ls"}

	_, execErr := silent.Exec(t.Context(), "held", args, nil, io.Discard, io.Discard)
	_, shellErr := silent.Shell(t.Context(), "held", "", nil, io.Discard, io.Discard)

	for _, err := range []error{execErr, shellErr} {
		if err == nil || !strings.Contains(err.Error(), `"held": it's running and doesn't answer`) {
			t.Fatal(err)
		}
	}

	// The first signal ends the longer wait of a shell.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	operations := []byte{<-asked, <-asked}

	go func() { operations = append(operations, <-asked); cancel() }()

	_, err := (Workloads{}).Shell(ctx, "held", "", nil, io.Discard, io.Discard)
	if !errors.Is(err, context.Canceled) || fmt.Sprint(err) != notStarted {
		t.Fatal(err)
	}

	found, err := silent.List(t.Context())

	err = errors.Join(err, silent.Delete(t.Context(), "held"))
	if err != nil || string(operations) != "RRR" || len(found) != 1 ||
		found[0].State != workload.LocalRunning {
		t.Fatalf("operations %q left %+v: %v", operations, found, err)
	}
}

// Once the command has ended, exec and shell say so from the record, and dial
// nothing. A command that ends while they wait for an answer is named too.
func TestExecAfterExit(t *testing.T) {
	t.Setenv("AFAKT_STORAGE_ASSETS", shortFolder(t))

	dir, listener, _ := heldSocket(t)
	record := filepath.Join(dir, "exited")
	silent := Workloads{answerWait: 100 * time.Millisecond}
	refused := func(command string, err error) {
		t.Helper()

		if !errors.Is(err, workload.ErrStopped) ||
			!strings.Contains(err.Error(), "has ended with status 3") {
			t.Fatalf("%s: %v", command, err)
		}
	}

	err := os.WriteFile(record, []byte("3"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, execErr := silent.Exec(t.Context(), "held", []string{"ls"}, nil, io.Discard, io.Discard)
	_, shellErr := silent.Shell(t.Context(), "held", "", nil, io.Discard, io.Discard)

	refused("exec", execErr)
	refused("shell", shellErr)

	unix, ok := listener.(*net.UnixListener)
	if !ok || unix.SetDeadline(time.Now().Add(100*time.Millisecond)) != nil ||
		os.Remove(record) != nil {
		t.Fatal("can't look for a connection")
	}

	conn, err := listener.Accept()
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("a connection after the exit:", conn, err)
	}

	err = unix.SetDeadline(time.Time{})
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		conn, err := listener.Accept()
		if err == nil {
			t.Cleanup(func() { _ = conn.Close() })

			_ = os.WriteFile(record, []byte("3"), 0o600)
		}
	}()

	_, execErr = silent.Exec(t.Context(), "held", []string{"ls"}, nil, io.Discard, io.Discard)
	refused("exec during the exit", execErr)
}

// TestExitStopsVM runs commands in real guests without --rm. Each VM ends with its
// command, with a terminal or without, and the files stay.
func TestExitStopsVM(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	t.Setenv("AFAKT_STORAGE_ASSETS", assets)
	installSupervisor(t, assets)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	var workloads Workloads

	for _, terminal := range []string{"", "xterm", "create"} {
		var (
			run            workload.LocalRun
			stdout, stderr bytes.Buffer
		)

		run.Command = []string{"sh", "-c", "echo out; echo kept >/workspace/kept; exit 3"}

		var (
			workloadID string
			code       = 3
			err        error
		)

		if terminal == "create" {
			workloadID, err = workloads.Create(ctx, run.Options, run.Command, io.Discard)
		} else {
			run.Streams = workload.Streams{Terminal: terminal, Input: terminal != ""}
			code, err = workloads.Run(ctx, run, strings.NewReader(""), &stdout, &stderr)
			workloadID, _, _ = strings.Cut(stderr.String(), "\n")

			if !strings.HasPrefix(stdout.String(), "out") {
				t.Fatalf("output: %q", stdout.String())
			}
		}

		if err != nil || code != 3 {
			t.Fatalf("%q: %d, %v, %q", terminal, code, err, stderr.String())
		}

		stopped(t, workloadID)

		_, execErr := workloads.Exec(ctx, workloadID, []string{"ls"}, nil, io.Discard, io.Discard)
		view, err := workloads.View(ctx, workloadID)

		if err != nil || view.State != workload.LocalExited || view.ExitCode == nil ||
			*view.ExitCode != 3 || len(view.Disks) == 0 || !errors.Is(execErr, workload.ErrStopped) {
			t.Fatalf("%q: %+v, %v, exec: %v", terminal, view, err, execErr)
		}

		err = workloads.Delete(ctx, workloadID)
		if err != nil {
			t.Fatal(err)
		}
	}
}

// stopped waits for the supervisor of the workload to end, and with it its VM,
// and expects a shutdown that saved.
func stopped(t *testing.T, workloadID string) {
	t.Helper()

	local, err := provider(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for began := time.Now(); ; time.Sleep(recordPoll) {
		lost, err := local.Lost(workloadID)
		if err != nil || time.Since(began) > time.Minute {
			t.Fatalf("the supervisor of %s goes on: %v", workloadID, err)
		}

		if lost {
			break
		}
	}

	view, err := local.View(workloadID)
	if err != nil {
		t.Fatal(err)
	}

	log, err := os.ReadFile(view.Log)
	if err != nil || strings.Contains(string(log), "save:") {
		t.Fatalf("no confirmed save: %v\n%s", err, log)
	}

	t.Log("stopped", workloadID)
}

// A locked disk fails the deletion of a running workload. The error names the
// command that deletes the rest, and that command then works.
func TestDeleteLockedDisk(t *testing.T) {
	t.Setenv("AFAKT_STORAGE_ASSETS", shortFolder(t))

	dir, listener, end := heldSocket(t)
	disk := filepath.Join(dir, "work")

	err := errors.Join(os.WriteFile(disk, nil, 0o600), unix.Chflags(disk, unix.UF_IMMUTABLE))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = unix.Chflags(disk, 0) })

	go acceptKill(listener, end)

	var workloads Workloads

	err = workloads.Delete(t.Context(), "held")
	want := dir + " is still there: unlinkat " + disk + ": operation not permitted: " +
		"fix that, and run 'afakt workload delete --local held'"

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("delete with a locked disk: %v", err)
	}

	old := time.Now().Add(-time.Minute) // As if someone had taken a moment.
	err = errors.Join(unix.Chflags(disk, 0), os.Chtimes(dir, old, old),
		workloads.Delete(t.Context(), "held"))
	_, statErr := os.Stat(dir)

	if err != nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("delete again: %v, %v", err, statErr)
	}
}

// acceptKill accepts one kill as a supervisor does, then ends.
func acceptKill(listener net.Listener, end func()) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}

	request := make([]byte, 33) // The key and the operation.
	_, _ = io.ReadFull(conn, request)
	_, _ = conn.Write(request[32:])
	_ = conn.Close()

	end()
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
		"unknown":   {check: errBooting, want: other},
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

	_, terminal := openShellPTY(t)

	before, err := term.GetState(int(terminal.Fd()))
	if errors.Join(err, unix.Mkfifo(config, 0o600)) != nil {
		t.Fatal(err)
	}

	var opts workload.LocalRun

	opts.Command, opts.Streams = []string{"sh"}, workload.Streams{Input: true, Terminal: xterm}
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

// standIn is a main process that a test plays.
type standIn struct {
	shellProcess

	follow  func(*workload.TerminalSize, io.Writer) error
	signals chan workload.Signal
}

func (p standIn) Follow(_ context.Context, size *workload.TerminalSize, out, _ io.Writer) error {
	return p.follow(size, out)
}

func (p standIn) Signal(sig workload.Signal) error {
	p.signals <- sig

	return nil
}

// newStandIn is a main process that starts at once. raw gets a value once the
// terminal is in raw mode, because only then does a size follow.
func newStandIn() (standIn, chan struct{}, *io.PipeReader) {
	reader, writer := io.Pipe()
	raw := make(chan struct{}, 1)
	proc := standIn{
		Process: nil, stdin: writer, wait: nil, killable: false,
		resize: func(workload.TerminalSize) error {
			select {
			case raw <- struct{}{}:
			default:
			}

			return nil
		},
		follow:  func(*workload.TerminalSize, io.Writer) error { return nil },
		signals: make(chan workload.Signal, 8),
	}

	return proc, raw, reader
}

// Keys, the leave keys of shell among them, output, the first size and the exit
// status pass between the terminal and the program.
func TestRunTerminal(t *testing.T) {
	t.Parallel()

	master, slave := openShellPTY(t)
	proc, raw, input := newStandIn()

	before, err := term.GetState(int(slave.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	proc.follow = func(size *workload.TerminalSize, _ io.Writer) error {
		if size == nil || *size != (workload.TerminalSize{Rows: 32, Columns: 100}) {
			t.Errorf("the program starts with the size %v", size)
		}

		return nil
	}

	var out strings.Builder

	proc.wait = func() (workload.Exit, error) {
		<-raw
		checkRaw(t, int(slave.Fd()), before)

		const keys = plainP + plainQ + "\x03\x04\x1aexit 3\r"

		typeKeys(t, master, keys)

		got := make([]byte, len(keys))
		_, err := io.ReadFull(input, got)

		if err != nil || string(got) != keys {
			t.Errorf("the program got %q: %v", got, err)
		}

		_, _ = io.WriteString(&out, "hi\r\n")

		return workload.Exit{Code: 3}, nil
	}

	code, _, err := attend(t.Context(), proc, true, slave, &out, io.Discard, nil)
	if code != 3 || err != nil || out.String() != "hi\r\n" {
		t.Fatalf("status %d, error %v, output %q", code, err, out.String())
	}
}

// checkMode fails the test if the terminal's mode isn't the one from before.
func checkMode(t *testing.T, terminal *os.File, before *term.State) {
	t.Helper()

	now, err := term.GetState(int(terminal.Fd()))
	if err != nil || !reflect.DeepEqual(before, now) {
		t.Errorf("the terminal's mode changed: %v", err)
	}
}

// However run returns, the terminal has its old mode again.
//
//nolint:cyclop,funlen,gocognit,goconst // Each way that run ends.
func TestRunRestoresTerminal(t *testing.T) {
	t.Parallel()

	for _, scenario := range []string{
		"failed start", "lost workload", "slow start", "second signal", "panic", "terminal gone",
	} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()

			master, slave := openShellPTY(t)

			before, err := term.GetState(int(slave.Fd()))
			if err != nil {
				t.Fatal(err)
			}

			proc, raw, _ := newStandIn()
			signals := make(chan os.Signal, 2)
			stuck := make(chan struct{})

			defer close(stuck)

			proc.wait = func() (workload.Exit, error) {
				<-raw
				checkRaw(t, int(slave.Fd()), before)

				switch scenario {
				case "lost workload":
					return workload.Exit{Code: 0}, io.ErrUnexpectedEOF
				case "panic":
					panic(scenario)
				case "second signal":
					signals <- syscall.SIGTERM

					signals <- syscall.SIGTERM
				case "terminal gone":
					_ = master.Close()
				}

				<-stuck

				return workload.Exit{Code: 0}, nil
			}

			switch scenario {
			case "second signal": // A size that waits for the program must not hold up run.
				proc.resize = func(workload.TerminalSize) error {
					raw <- struct{}{}

					<-stuck

					return nil
				}
			case "failed start":
				proc.follow = func(*workload.TerminalSize, io.Writer) error { return io.ErrUnexpectedEOF }
			case "slow start": // Ctrl-C twice while the guest starts the program.
				proc.follow = func(*workload.TerminalSize, io.Writer) error {
					checkMode(t, slave, before)

					signals <- os.Interrupt

					signals <- os.Interrupt

					<-stuck

					return nil
				}
			}

			var recovered any

			func() {
				defer func() { recovered = recover() }()

				_, _, err = attend(t.Context(), proc, true, slave, io.Discard, io.Discard, signals)
			}()

			panics := scenario == "panic"
			if panics != (recovered != nil) || !panics && err == nil {
				t.Fatalf("error %v, panic %v", err, recovered)
			}

			// The supervisor hangs up a program whose terminal is gone. run doesn't kill it.
			if scenario != "terminal gone" {
				checkMode(t, slave, before)
			} else if !strings.HasPrefix(err.Error(), stoppedWaiting) || len(proc.signals) != 0 {
				t.Fatalf("error %v, %d signals", err, len(proc.signals))
			}
		})
	}
}

// The program ends up with the window's last size, however many changes come
// before and after it runs. The real terminal and signals rule out a synctest bubble.
func TestRunSizes(t *testing.T) {
	t.Parallel()

	_, slave := openShellPTY(t)
	window := new(resizing)
	window.slave = slave

	rapid.Check(t, func(run *rapid.T) {
		changes := rapid.SliceOfN(rapid.Make[workload.TerminalSize]().Filter(
			func(size workload.TerminalSize) bool { return size.Rows > 0 && size.Columns > 0 },
		), 1, 5)
		early, late := changes.Draw(run, "during the start"), changes.Draw(run, "while it runs")
		sent := make(chan workload.TerminalSize, 64)
		proc, _, _ := newStandIn()
		last := late[len(late)-1]
		change := func(sizes []workload.TerminalSize) {
			for _, next := range sizes {
				_ = window.change(next) // A size that isn't set never arrives.
			}
		}
		proc.resize = func(got workload.TerminalSize) error {
			sent <- got

			return nil
		}
		proc.follow = func(*workload.TerminalSize, io.Writer) error {
			change(early)

			return nil
		}
		proc.wait = func() (workload.Exit, error) {
			change(late)

			var got workload.TerminalSize

			for limit := time.After(time.Second); got != last; {
				select {
				case got = <-sent:
				case <-limit:
					return workload.Exit{Code: 0}, fmt.Errorf("%w: got %v", errSize, got)
				}
			}

			return workload.Exit{Code: 0}, nil
		}

		_, _, err := attend(t.Context(), proc, true, slave, io.Discard, io.Discard, nil)
		if err != nil {
			run.Fatal(err)
		}
	})
}
