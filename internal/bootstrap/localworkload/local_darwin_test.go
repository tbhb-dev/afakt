// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Test the private workload matching predicate.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/workload"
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

func TestCreateRefusesCommand(t *testing.T) {
	t.Parallel()

	var opts workload.LocalOptions

	// JSON would alter the first, and the second doesn't fit in a guest request.
	for _, arg := range []string{"\xff", strings.Repeat("a", 32<<10)} {
		_, err := (Workloads{}).Create(t.Context(), opts, []string{"echo", arg})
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

		_, err := (Workloads{}).Create(t.Context(), opts, nil)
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
			return errors.Join(os.Mkdir(run, 0o700), listenLink(t, run),
				os.Chmod(run, 0o755)) //nolint:gosec // The folder has to be open to others.
		},
		"stale socket": staleLinkSocket,
	} {
		t.Run(name, func(t *testing.T) {
			assets := shortFolder(t)
			run := filepath.Join(assets, "run")

			err := setup(t, run)
			if err != nil {
				t.Fatal(err)
			}

			t.Setenv("AFAKT_STORAGE_ASSETS", assets)

			_, err = (Workloads{}).Create(t.Context(), opts, nil)
			if fault, ok := faults.Of(err); !ok || fault != faults.ModelSocketMissing {
				t.Errorf("%s: %v", name, err)
			}

			for _, sub := range []string{"state", "local"} {
				_, statErr := os.Stat(filepath.Join(assets, sub))
				if !errors.Is(statErr, os.ErrNotExist) {
					t.Errorf("%s: %s folder error %v", name, sub, statErr)
				}
			}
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

	workloadID, err := workloads.Create(ctx, opts, nil)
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
		opts           workload.LocalOptions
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

	code, err := workloads.Run(ctx, opts, strings.Fields("echo booted"), false, &stdout, &stderr)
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

// The first signal reaches a main process, and the second stops the wait.
func TestWait(t *testing.T) {
	t.Parallel()

	guest, _ := newExecGuest(t)
	reader, writer := io.Pipe()
	signals := make(chan os.Signal, 2)

	go func() {
		lines := bufio.NewReader(reader)
		// One line says the trap is set, and the next that it ran.
		for range 2 {
			_, _ = lines.ReadString('\n')

			signals <- os.Interrupt
		}

		_, _ = io.Copy(io.Discard, lines)
	}()

	var command workload.Command

	command.Args = shellArgs(`trap echo INT; echo; while :; do sleep 0.05; done`)

	proc, err := guest.Start(t.Context(), command, writer, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = proc.Signal(workload.Kill) }()

	_, err = wait(proc, signals)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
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
	if !errors.Is(err, context.Canceled) || err.Error() != notStarted {
		t.Fatal(err)
	}

	found, err := silent.List(t.Context())

	err = errors.Join(err, silent.Delete(t.Context(), "held"))
	if err != nil || string(operations) != "RRR" || len(found) != 1 ||
		found[0].State != workload.LocalRunning {
		t.Fatalf("operations %q left %+v: %v", operations, found, err)
	}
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
