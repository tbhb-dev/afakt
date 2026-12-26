// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

var _ error = syscall.Errno(0)

func vzFixture(t *testing.T) (vmprovider.Provider, workload.WorkloadSpec) {
	t.Helper()

	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	//nolint:gosec // Test asset directory supplied by the operator.
	data, err := os.ReadFile(filepath.Join(assets, "digest"))
	check(t, err)

	var spec workload.WorkloadSpec

	spec.ImageRef = "alpine@" + strings.TrimSpace(string(data))
	spec.Labels = map[string]string{"afakt.workload": t.Name()}

	return vmprovider.Provider{
		Cache: filepath.Join(t.TempDir(), "cache"), Logs: "", Sockets: "",
		Assets: assets,
		Binary: filepath.Join(assets, "afakt-workload"),
		State:  filepath.Join(assets, "run"),
		// A test has nobody to tell.
		Progress: nil,
	}, spec
}

func shell(spec string) workload.Command {
	return workload.Command{
		TTY:  false,
		Size: nil,
		Env:  nil,
		Dir:  "",
		Args: []string{"sh", "-c", spec},
	}
}

func TestOpenEgressUnsupported(t *testing.T) {
	t.Parallel()
	state := filepath.Join(t.TempDir(), "run")

	var provider vmprovider.Provider

	var spec workload.WorkloadSpec

	provider.State = state
	spec.Egress = workload.EgressOpen

	guest, err := provider.Launch(t.Context(), spec)
	if guest != nil || !errors.Is(err, workload.ErrUnsupported) ||
		!strings.Contains(err.Error(), "open egress on a local workload") {
		t.Fatalf("expected unsupported open egress, got %v, %v", guest, err)
	}

	_, err = os.Stat(state)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("launch created state: %v", err)
	}
}

//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestTrial(t *testing.T) {
	provider, spec := vzFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	now := time.Now()
	step := func(name string) { t.Log(name, time.Since(now)); now = time.Now() }

	guest, err := launchWithControlCheck(ctx, t, provider, spec)
	if err != nil || guest == nil {
		t.Errorf("launch failed: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	step("launch")
	check(t, guest.Health(ctx))
	step("health")

	// Virtio bus devices are visible even when the guest lacks their drivers.
	var devices bytes.Buffer

	exit, err := guest.Exec(
		ctx,
		shell(`devices=$(cat /sys/bus/virtio/devices/*/device) && printf '%s\n' "$devices" | sort`),
		nil,
		&devices,
		os.Stderr,
	)
	check(t, err)
	t.Logf("guest virtio device types:\n%s", devices.String())

	// Three block devices (base, scratch, workspace), entropy, and socket.
	if exit.Code != 0 || devices.String() != "0x0002\n0x0002\n0x0002\n0x0004\n0x0013\n" {
		t.Fatal("expected only block, entropy, and socket devices", exit, devices.String())
	}

	var buf bytes.Buffer

	exit, err = guest.Exec(
		ctx,
		shell("echo ok >/workspace/test && cp /workspace/test /result/test"),
		nil,
		io.Discard,
		&buf,
	)
	check(t, err)

	if exit.Code != 0 {
		t.Fatal(exit, buf.String())
	}

	step("exec")
	check(t, guest.Shutdown(ctx))
	discardKept(t, provider)
	step("shutdown")
}

//nolint:ireturn // The fixture uses the Guest port returned by Provider.
func launchWithControlCheck(ctx context.Context, t *testing.T, provider vmprovider.Provider,
	spec workload.WorkloadSpec,
) (port.Guest, error) {
	t.Helper()

	probeCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	checked := make(chan error, 1)

	go func() { checked <- checkControlDuringBoot(probeCtx, provider.State) }()

	guest, err := provider.Launch(ctx, spec)
	if err == nil {
		result := <-checked
		if !errors.Is(result, io.EOF) {
			t.Error("connection without key was not refused during boot", result)
		}
	}

	return guest, errors.Join(err)
}

func checkControlDuringBoot(ctx context.Context, state string) error {
	for ctx.Err() == nil {
		paths, err := filepath.Glob(filepath.Join(state, "*", "control"))
		if err != nil || len(paths) > 1 {
			return os.ErrInvalid
		}

		if len(paths) == 1 {
			conn, err := new(net.Dialer).DialContext(ctx, "unix", paths[0])
			if err == nil {
				defer func() { _ = conn.Close() }()

				err = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
				if err != nil {
					return errors.Join(err)
				}

				var reply [1]byte

				_, err = conn.Read(reply[:])

				return errors.Join(err)
			}
		}

		time.Sleep(10 * time.Millisecond)
	}

	return errors.Join(ctx.Err())
}

//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestContract(t *testing.T) {
	provider, spec := vzFixture(t)

	vmprovidertest.Run(
		t,
		vmprovidertest.Fixture{
			Timeout:    60 * time.Second,
			VMProvider: provider,
			Spec:       spec,
			Echo:       shell("cat; exit 7"),
			Block:      shell("exec cat"),
		},
	)
}

// fillMemory starts more programs than a small guest has memory for, and prints
// "full" and then the exit status of each. Each shell holds 32 MiB.
const fillMemory = `for i in $(seq 80); do
(x=$(head -c 33554432 /dev/zero | tr "\0" a); sleep 20; exit $((${#x} - 33554432))) & pids="$pids $!"
done; sleep 10; echo full; for pid in $pids; do wait $pid; echo $?; done`

// While programs use up a workload's memory, it takes commands and has its files.
// The kernel ends some of the programs, and the others go on.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestFullMemory(t *testing.T) {
	provider, spec := vzFixture(t)
	spec.Resources.MemoryBytes = 1 << 30

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	guest, err := provider.Launch(ctx, spec)
	if err != nil || guest == nil {
		t.Errorf("launch failed: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	run := func(limit time.Duration, script string) string {
		var out bytes.Buffer

		limited, stop := context.WithTimeout(ctx, limit)
		defer stop()

		exit, err := guest.Exec(limited, shell(script), nil, &out, io.Discard)
		if err != nil || exit.Code != 0 {
			t.Errorf("%s: status %d, %v", script, exit.Code, err)
		}

		return out.String()
	}

	run(time.Minute, "echo kept >/workspace/file")

	filled := make(chan string, 1)

	go func() { filled <- run(time.Minute, fillMemory) }()

	for range 10 {
		time.Sleep(time.Second)

		began := time.Now()

		got := run(10*time.Second, "cat /workspace/file")
		if got != "kept\n" {
			t.Errorf("the file has %q", got)
		}

		t.Log("answered after", time.Since(began))
	}

	statuses := <-filled

	ended, survived := strings.Count(statuses, "137\n"), strings.Count(statuses, "\n0\n")
	if ended == 0 || survived == 0 {
		t.Errorf("no program ended, or all did: %q", statuses)
	}
}

func supervisor(t *testing.T, provider vmprovider.Provider) *os.Process {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(provider.State, "*", "pid"))
	if err != nil {
		t.Fatal(err)
	}

	if files == nil || len(files) != 1 {
		t.Errorf("expected one supervisor record, got %v", files)

		return new(os.Process)
	}

	data, err := os.ReadFile(files[0])
	check(t, err)
	pid, err := strconv.Atoi(string(data))
	check(t, err)

	child, err := os.FindProcess(pid)
	if err != nil || child == nil {
		t.Errorf("missing supervisor: %v", err)

		return new(os.Process)
	}

	return child
}

//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestCrash(t *testing.T) {
	provider, spec := vzFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	guest, err := provider.Launch(ctx, spec)
	if err != nil || guest == nil {
		t.Errorf("launch failed: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	watcher, ok := guest.(interface{ Done() <-chan struct{} })
	if !ok {
		t.Fatal("guest does not expose Done")
	}

	proc, err := guest.Start(ctx, shell("sleep 60"), io.Discard, io.Discard)
	if err != nil || proc == nil {
		t.Fatalf("start failed: %v", err)

		return
	}

	child := supervisor(t, provider)
	check(t, child.Kill())
	awaitCrash(ctx, t, watcher.Done(), proc)

	// For an unmanaged guest, reap removes the folder before closing Done.
	checkEmptyState(t, provider)

	// Kill only verifies nothing remained on disk; reap removed the files.
	check(t, guest.Kill(ctx))
	checkEmptyState(t, provider)
	t.Log("killed", child.Pid, "parent", os.Getpid(), "no disks")
}

func awaitCrash(ctx context.Context, t *testing.T, done <-chan struct{}, proc port.Process) {
	t.Helper()

	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("guest did not report supervisor exit:", ctx.Err())
	}

	waitErr := make(chan error, 1)

	go func() {
		_, err := proc.Wait()
		waitErr <- err
	}()

	select {
	case err := <-waitErr:
		if err == nil {
			t.Fatal("command succeeded after supervisor crash")
		}
	case <-ctx.Done():
		t.Fatal("command hung after supervisor crash:", ctx.Err())
	}
}

//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestRestart(t *testing.T) {
	provider, spec := vzFixture(t)
	if os.Getenv("AFAKT_FIRST_PARENT") == "1" {
		firstWorker(t, provider, spec)

		return
	}

	//nolint:gosec // Re-execute this test as the first worker.
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRestart$")

	cmd.Env = append(os.Environ(), "AFAKT_FIRST_PARENT=1")

	var first bytes.Buffer

	cmd.Stdout = io.MultiWriter(os.Stdout, &first)
	cmd.Stderr = os.Stderr
	check(t, cmd.Run())
	child := supervisor(t, provider)

	specs, _, err := provider.Running()
	if err != nil || specs == nil || len(specs) != 1 {
		t.Errorf("discover: %v, %v", specs, err)

		return
	}

	guest, err := provider.Launch(t.Context(), specs[0])
	if err != nil || guest == nil {
		t.Errorf("launch failed: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	id := bootID(t, guest)
	sameBoot := strings.Contains(first.String(), "boot_id="+id+"\n")

	if !sameBoot || child.Pid != supervisor(t, provider).Pid {
		t.Fatal("rebooted")
	}

	t.Log("parents", cmd.Process.Pid, os.Getpid(), "same boot ID and child", child.Pid)
	// A stopped supervisor cannot read the control socket.
	check(t, child.Signal(syscall.SIGSTOP))
	defer func() {
		if t.Failed() {
			_ = child.Kill()
		}
	}()

	check(t, guest.Kill(t.Context()))
	checkEmptyState(t, provider)
}

func TestStaleDisks(t *testing.T) {
	t.Parallel()

	var provider vmprovider.Provider

	provider.State = t.TempDir()
	dir := filepath.Join(provider.State, "stale")
	check(t, os.MkdirAll(dir, 0o700))

	for _, name := range []string{"owner", "spec", "work", "scratch"} {
		check(t, os.WriteFile(filepath.Join(dir, name), []byte("{"), 0o600))
	}

	//nolint:gosec // The test created the lock in its temporary directory.
	owner, err := os.Open(filepath.Join(dir, "owner"))
	check(t, err)

	defer func() { _ = owner.Close() }()

	check(t, syscall.Flock(int(owner.Fd()), syscall.LOCK_EX))

	specs, _, err := provider.Running()
	check(t, err)

	if len(specs) != 0 {
		t.Fatal(specs)
	}

	_, err = os.Stat(filepath.Join(dir, "work"))
	check(t, err)

	check(t, syscall.Flock(int(owner.Fd()), syscall.LOCK_UN))

	_, _, err = provider.Running()
	check(t, err)
	_, err = os.Stat(filepath.Join(dir, "work"))
	check(t, err)
}

func checkEmptyState(t *testing.T, provider vmprovider.Provider) {
	t.Helper()

	files, err := os.ReadDir(provider.State)
	check(t, err)

	if len(files) != 0 {
		t.Fatalf("leftover state: %v", files)
	}
}

// discardKept fails unless a shutdown kept its one workspace disk, and then
// deletes the folder.
func discardKept(t *testing.T, provider vmprovider.Provider) {
	t.Helper()

	disks, err := filepath.Glob(filepath.Join(provider.State, "*", "work"))
	check(t, err)

	if disks == nil || len(disks) != 1 {
		t.Fatalf("workspace disks: %v", disks)

		return
	}

	check(t, os.RemoveAll(filepath.Dir(disks[0])))
	checkEmptyState(t, provider)
}

func firstWorker(t *testing.T, provider vmprovider.Provider, spec workload.WorkloadSpec) {
	t.Helper()

	guest, err := provider.Launch(t.Context(), spec)
	if err != nil || guest == nil {
		t.Errorf("launch failed: %v", err)

		return
	}

	// The parent process reads this line to compare boots.
	_, err = io.WriteString(os.Stdout, "boot_id="+bootID(t, guest)+"\n")
	check(t, err)
}

// bootID reads the guest kernel's identifier for this boot. It needs no
// writable workspace, which nothing prepares on this launch path.
func bootID(t *testing.T, guest port.Guest) string {
	t.Helper()

	var out bytes.Buffer

	exit, err := guest.Exec(
		t.Context(),
		shell("cat /proc/sys/kernel/random/boot_id"),
		nil,
		&out,
		os.Stderr,
	)
	check(t, err)

	id := strings.TrimSpace(out.String())
	if exit.Code != 0 || id == "" {
		t.Fatal("no boot ID", exit)
	}

	return id
}

//nolint:paralleltest // Uses the shared signed VZ fixture.
func TestTerminateFence(t *testing.T) {
	provider, spec := vzFixture(t)
	ctx := t.Context()
	spec.Owner = workload.Owner{WorkloadID: spec.Labels["afakt.workload"], Generation: 1}

	old, err := provider.Launch(ctx, spec)
	if err != nil || old == nil {
		t.Errorf("launch: %v", err)

		return
	}

	defer func() { _ = old.Kill(context.Background()) }()

	pid := supervisor(t, provider).Pid

	spec.Owner = workload.Owner{WorkloadID: "other", Generation: 2}

	_, err = provider.Launch(ctx, spec)
	if err == nil {
		t.Fatal("adopted a different workload")
	}

	spec.Owner = workload.Owner{WorkloadID: spec.Labels["afakt.workload"], Generation: 2}

	next, err := provider.Launch(ctx, spec)
	if err != nil || next == nil {
		t.Errorf("launch: %v", err)

		return
	}

	defer func() { _ = next.Kill(context.Background()) }()

	if old.Shutdown(ctx) == nil || old.Kill(ctx) == nil {
		t.Fatal("superseded worker stopped guest")
	}

	check(t, next.Health(ctx))

	if supervisor(t, provider).Pid != pid {
		t.Fatal("supervisor replaced")
	}

	check(t, next.Shutdown(ctx))
	discardKept(t, provider)
}

// TestKeylessKill sends a kill to a running guest with no key and with a wrong
// one. Both connections get nothing back, and the guest keeps running.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestKeylessKill(t *testing.T) {
	provider, spec := vzFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	guest, err := provider.Launch(ctx, spec)
	if err != nil || guest == nil {
		t.Errorf("launch failed: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	child := supervisor(t, provider)

	sockets, err := filepath.Glob(filepath.Join(provider.State, "*", "control"))
	check(t, err)

	if sockets == nil || len(sockets) != 1 {
		t.Errorf("expected one control socket, got %v", sockets)

		return
	}

	// The wrong key is as long as a real one, so the supervisor compares it.
	requests := []struct {
		name string
		data []byte
	}{
		{name: "no key", data: []byte("K")},
		{name: "wrong key", data: append(bytes.Repeat([]byte{'x'}, 32), 'K')},
	}
	for _, request := range requests {
		reply, err := sendControl(ctx, sockets[0], request.data)
		// Closing with unread bytes can reset the connection instead of ending it.
		if len(reply) != 0 || (err != nil && !errors.Is(err, syscall.ECONNRESET)) {
			t.Fatalf("%s: got %q, %v", request.name, reply, err)
		}

		t.Logf("%s: closed with %d reply bytes, error %v", request.name, len(reply), err)
	}

	check(t, guest.Health(ctx))

	if supervisor(t, provider).Pid != child.Pid {
		t.Fatal("supervisor replaced")
	}

	t.Log("guest still healthy under supervisor", child.Pid)
	check(t, guest.Shutdown(ctx))
	discardKept(t, provider)
}

func sendControl(ctx context.Context, socket string, request []byte) ([]byte, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, errors.Join(err)
	}
	defer func() { _ = conn.Close() }()

	err = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err == nil {
		_, err = conn.Write(request)
	}

	if err != nil {
		return nil, errors.Join(err)
	}

	reply, err := io.ReadAll(conn)

	return reply, errors.Join(err)
}

// TestRepeatedDial covers a workload that dials the host port over and over.
// The supervisor must keep answering on its control socket and keep its VM.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestRepeatedDial(t *testing.T) {
	provider, spec := vzFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()

	helper := dialHelper(ctx, t)

	defer func() { _ = helper.Close() }()

	guest, err := provider.Launch(ctx, spec)
	if err != nil || guest == nil {
		t.Errorf("launch failed: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	child := supervisor(t, provider)

	var out bytes.Buffer

	script := "cat >/tmp/dial && chmod +x /tmp/dial && /tmp/dial"

	exit, err := guest.Exec(ctx, shell(script), helper, &out, os.Stderr)
	check(t, err)

	if exit.Code != 0 {
		t.Fatal(exit, out.String())
	}

	t.Log("guest dials:", strings.TrimSpace(out.String()))

	// The supervisor answers on its control socket and still owns the VM.
	sockets, err := filepath.Glob(filepath.Join(provider.State, "*", "control"))
	check(t, err)

	if sockets == nil || len(sockets) != 1 {
		t.Errorf("expected one control socket, got %v", sockets)

		return
	}

	conn, err := new(net.Dialer).DialContext(ctx, "unix", sockets[0])
	if err != nil || conn == nil {
		t.Errorf("control socket: %v", err)

		return
	}

	check(t, conn.Close())
	bootID(t, guest) // It runs a command.

	if supervisor(t, provider).Pid != child.Pid {
		t.Fatal("supervisor replaced")
	}

	check(t, guest.Shutdown(ctx))
	discardKept(t, provider)
}

// The guest's key is gone once it has signed in. A shutdown keeps the workspace,
// also if nobody confirms that it's saved.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestSignedInSupervisor(t *testing.T) {
	provider, spec := vzFixture(t)

	for _, want := range []error{nil, workload.ErrUnsaved} {
		guest, err := provider.Launch(t.Context(), spec)
		if err != nil || guest == nil {
			t.Fatalf("launch: %v", err)

			return
		}

		defer func() { _ = guest.Kill(context.Background()) }()

		files, err := filepath.Glob(filepath.Join(provider.State, "*", "boot", "*"))
		if err != nil || len(files) != 0 {
			t.Fatalf("boot files after the sign-in: %v, %v", files, err)
		}

		bootID(t, guest) // It runs a command.

		if want != nil { // A stopped supervisor can't pass on the request.
			check(t, supervisor(t, provider).Signal(syscall.SIGSTOP))
		}

		err = guest.Shutdown(t.Context())
		if !errors.Is(err, want) {
			t.Fatalf("shutdown: %v, want %v", err, want)
		}

		discardKept(t, provider)
	}
}

// dialHelper builds the guest-side program that dials the host port repeatedly.
func dialHelper(ctx context.Context, t *testing.T) *os.File {
	t.Helper()

	dial := filepath.Join(t.TempDir(), "dial")
	//nolint:gosec // Fixed arguments build a helper from this repository.
	build := exec.CommandContext(
		ctx, "go", "build", "-mod=vendor", "-o", dial, "./testdata/dial",
	)

	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0")
	build.Stderr = os.Stderr
	check(t, build.Run())

	//nolint:gosec // The path is inside this test's temporary directory.
	helper, err := os.Open(dial)
	check(t, err)

	return helper
}

// TestSandboxedSupervisor boots a managed guest while the supervisor runs under
// a profile that lets it fork nothing and execute only its own binary. The
// images come from the registry, fetched by this process.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestSandboxedSupervisor(t *testing.T) {
	provider, spec := vzFixture(t)
	spec.ImageRef = "alpine"
	spec.Owner = workload.Owner{WorkloadID: spec.Labels["afakt.workload"], Generation: 1}

	binary, err := filepath.EvalSymlinks(provider.Binary)
	check(t, err)

	profile := `(version 1)(allow default)(deny process-fork)(deny process-exec*)` +
		`(allow process-exec (literal ` + strconv.Quote(binary) + `))`

	// The profile is in force: a shell under it can't even be executed.
	//nolint:gosec // Fixed arguments around the test's own profile.
	control := exec.CommandContext(t.Context(), "/usr/bin/sandbox-exec", "-p", profile,
		"/bin/sh", "-c", ":")

	output, err := control.CombinedOutput()
	if err == nil {
		t.Fatal("profile allowed another program")
	}

	t.Logf("control: %s%v", output, err)

	// sandbox-exec execs the supervisor, keeping its process and descriptors.
	provider.Binary = filepath.Join(t.TempDir(), "sandboxed")
	script := "#!/bin/sh\nexec /usr/bin/sandbox-exec -p '" + profile + "' '" + binary + "'\n"
	//nolint:gosec // A wrapper in the test directory.
	check(t, os.WriteFile(provider.Binary, []byte(script), 0o700))

	guest, err := provider.Launch(t.Context(), spec)
	if err != nil || guest == nil {
		t.Errorf("launch failed: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	var out bytes.Buffer

	exit, err := guest.Exec(t.Context(), shell("cat /etc/os-release"), nil, &out, os.Stderr)
	check(t, err)

	if exit.Code != 0 {
		t.Fatal(exit)
	}

	t.Logf("profile: %s", profile)
	t.Logf("guest under supervisor %d:\n%s", supervisor(t, provider).Pid, out.String())
	check(t, guest.Shutdown(t.Context()))
	discardKept(t, provider)
}

// progress keeps what a workload has printed.
type progress struct {
	mu  sync.Mutex
	out bytes.Buffer
}

func (p *progress) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	n, err := p.out.Write(data)

	return n, errors.Join(err)
}

// read returns the number of big files written and the last number saved.
func (p *progress) read() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	var files, saved int

	for line := range strings.Lines(p.out.String()) {
		number, err := strconv.Atoi(strings.TrimSpace(line))

		switch {
		case !strings.HasSuffix(line, "\n"):
		case err == nil:
			saved = number
		default:
			files++
		}
	}

	return files, saved
}

// TestShutdownWhileWriting shuts down a guest in the middle of writing a lot of
// data, while a command appends to a file without a pause. Each save must be
// confirmed, and the file the workload never synced must be on the disk
// afterward without a zero byte. Every second run ignores TERM.
// AFAKT_SAVE_RUNS sets the number of runs.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestShutdownWhileWriting(t *testing.T) {
	provider, spec := vzFixture(t)

	runs, err := strconv.Atoi(cmp.Or(os.Getenv("AFAKT_SAVE_RUNS"), "1"))
	check(t, err)

	for run := 1; run <= runs; run++ {
		trap := ""
		if run%2 == 0 {
			trap = `trap "" TERM; `
		}

		saveWhileWriting(t, provider, spec, fmt.Sprintf("run %d/%d %s", run, runs, trap), trap)
	}
}

func saveWhileWriting(
	t *testing.T, provider vmprovider.Provider, spec workload.WorkloadSpec, name, trap string,
) {
	t.Helper()

	const script = `(n=0; while :; do n=$((n+1)); echo $n >>/workspace/saved; done) &
(while :; do tail -n 1 /workspace/saved; sleep 0.1; done) &
i=0; while :; do i=$((i+1)); dd if=/dev/zero of=/tmp/$((i%2)) bs=1M count=384 && echo written; done`

	guest, err := provider.Launch(t.Context(), spec)
	if err != nil || guest == nil {
		t.Fatalf("launch: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	var written progress

	_, err = guest.Start(t.Context(), shell(trap+script), &written, io.Discard)
	check(t, err)

	waitForWrites(t, &written)

	log := keep(t, provider)

	_, saved := written.read()
	start := time.Now()
	err = guest.Shutdown(t.Context())
	took := time.Since(start).Round(time.Millisecond)

	if err != nil {
		output, readErr := io.ReadAll(log)
		check(t, readErr)
		t.Errorf("%s: %v after %v, supervisor log:\n%s", name, err, took, output)
	}

	found := lastSaved(t, provider, spec)
	if found < saved {
		t.Errorf("%s: the saved file ends at %d, not %d", name, found, saved)
	} else if err == nil {
		t.Logf("%s: save confirmed in %v, file read back to %d of %d", name, took, found, saved)
	}

	checkEmptyState(t, provider)
}

// keep links the workspace disk and opens the supervisor's log. Both outlast the
// folder, which the next launch empties.
func keep(t *testing.T, provider vmprovider.Provider) *os.File {
	t.Helper()

	disks, err := filepath.Glob(filepath.Join(provider.State, "*", "work"))
	check(t, err)

	if disks == nil || len(disks) != 1 {
		t.Fatalf("workspace disks: %v", disks)

		return nil
	}

	kept := filepath.Join(provider.Assets, "workspaces", "kept.ext4")
	check(t, os.MkdirAll(filepath.Dir(kept), 0o700))
	_ = os.Remove(kept) // The last run's.
	check(t, os.Link(disks[0], kept))
	t.Cleanup(func() { _ = os.Remove(kept) })

	log, err := os.Open(filepath.Join(filepath.Dir(disks[0]), "supervisor.log"))
	check(t, err)
	t.Cleanup(func() { _ = log.Close() })

	return log
}

// waitForWrites waits until two big files are down, so a third is being written.
func waitForWrites(t *testing.T, written *progress) {
	t.Helper()

	deadline := time.Now().Add(time.Minute)

	for files, saved := written.read(); files < 2 || saved == 0; files, saved = written.read() {
		if time.Now().After(deadline) {
			t.Fatal("the workload wrote nothing")
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// lastSaved boots a guest on the kept disk, fails on a zero byte in the saved
// file and reads the last number in it.
func lastSaved(t *testing.T, provider vmprovider.Provider, spec workload.WorkloadSpec) int {
	t.Helper()

	const read = `tr -dc '\000' </workspace/saved | wc -c
grep -a -x '[0-9][0-9]*' /workspace/saved | tail -n 1`

	var space workload.Workspace

	space.ArtifactDigest = "kept"
	spec.Workspace = &space

	guest, err := provider.Launch(t.Context(), spec)
	if err != nil || guest == nil {
		t.Fatalf("launch on the kept disk: %v", err)

		return 0
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	var out bytes.Buffer

	exit, err := guest.Exec(t.Context(), shell(read), nil, &out, os.Stderr)
	check(t, err)

	var zeros, found int

	_, err = fmt.Sscan(out.String(), &zeros, &found)
	if exit.Code != 0 || err != nil {
		t.Errorf("read the saved file: exit %d, %q", exit.Code, out.String())
	}

	if zeros != 0 {
		t.Errorf("the saved file holds %d zero bytes", zeros)
	}

	return found
}

// TestEmptyInput ends each command's input at once and sends no signal, as a
// managed workload's exec does. Every command must end.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestEmptyInput(t *testing.T) {
	provider, spec := vzFixture(t)

	guest, err := provider.Launch(t.Context(), spec)
	if err != nil || guest == nil {
		t.Fatalf("launch: %v", err)

		return
	}

	defer func() { _ = guest.Kill(context.Background()) }()

	start := time.Now()

	var slowest time.Duration

	for run := range 100 {
		took, err := catNothing(t.Context(), guest)
		if err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}

		slowest = max(slowest, took)
	}

	t.Logf("100 ended in %v, slowest %v", time.Since(start), slowest)

	// The main command holds one of the guest's 16 calls.
	const together = 15

	results := make(chan error, together)
	for range together {
		go func() { _, err := catNothing(t.Context(), guest); results <- err }()
	}

	for range together {
		check(t, <-results)
	}

	t.Logf("%d started together ended", together)
	check(t, guest.Shutdown(t.Context()))
	discardKept(t, provider)
}

func catNothing(ctx context.Context, guest port.Guest) (time.Duration, error) {
	start := time.Now()

	proc, err := guest.Start(ctx, shell("exec cat"), io.Discard, io.Discard)
	if err != nil {
		return 0, errors.Join(err)
	}

	err = proc.Stdin().Close()
	if err != nil {
		return 0, errors.Join(err)
	}

	ended := make(chan error, 1)

	go func() {
		exit, err := proc.Wait()
		if err == nil && exit.Code != 0 {
			err = fmt.Errorf("exit status %d: %w", exit.Code, os.ErrInvalid)
		}

		ended <- err
	}()

	select {
	case err = <-ended:
		return time.Since(start), errors.Join(err)
	case <-time.After(10 * time.Second):
		return 0, fmt.Errorf("still running: %w", context.DeadlineExceeded)
	}
}

// TestAgentMacWorkload runs a real Mac guest through AgentLauncher and RunHarness
// using the offline Alpine digest fixture.
func TestAgentMacWorkload(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	t.Setenv("AFAKT_STORAGE_ASSETS", assets)

	digest := installMacSupervisor(t, assets)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)

	defer cancel()

	var local localworkload.Workloads

	req := launchFor(agentAlpha)
	req.ImageDigest, req.Prompt = digest, "- reply from mac"
	agent := app.Agent{Run: func(
		rctx context.Context, opts workload.LocalOptions, argv []string, out, stderr io.Writer,
	) (string, int, error) {
		if opts.Image != workload.PrivateImage+"@"+digest ||
			!slices.Equal(argv, []string{"claude", "-p", "--", req.Prompt}) {
			return "", -1, fmt.Errorf("%w: launch %q %q", os.ErrInvalid, opts.Image, argv)
		}

		opts.Image = "alpine@" + digest
		cmd := []string{"sh", "-c", `printf '%s' "$1"`, "--", argv[3]}

		return local.RunMain(rctx, opts, cmd, out, stderr)
	}}

	srv := temporalserver.Start("agent-mac-test")
	t.Cleanup(srv.Stop)
	pollAgent(t, srv.GetDefaultClient(), workflow.AgentLauncher, &activities.AgentHarness{
		Worker: agentAlpha, Run: agent.Launch, View: local.View, Log: nil, Beat: 0,
	})

	var got workload.AgentResult
	check(t, runAgent(ctx, srv.GetDefaultClient(), req, workflow.AgentLauncher, 2*time.Minute).
		Get(ctx, &got))

	_, gone := local.View(ctx, got.WorkloadID)
	if got.Outcome != agentrun.Succeeded || got.Worker != agentAlpha ||
		got.Stdout != req.Prompt || !errors.Is(gone, os.ErrNotExist) {
		t.Fatalf("result=%+v gone=%v", got, gone)
	}
}

func installMacSupervisor(t *testing.T, assets string) string {
	t.Helper()

	exe, err := os.Executable()
	bin, readErr := os.ReadFile(filepath.Join(assets, "afakt-workload")) //nolint:gosec // Test.
	raw, digErr := os.ReadFile(filepath.Join(assets, "digest"))          //nolint:gosec // Test.
	sup := filepath.Join(filepath.Dir(exe), "afakt-workload")
	writeErr := os.WriteFile(sup, bin, 0o700) //nolint:gosec // Executable supervisor.
	check(t, errors.Join(err, readErr, digErr, writeErr))
	t.Cleanup(func() { _ = os.Remove(sup) })

	return strings.TrimSpace(string(raw))
}
