// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/hypervisortest"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

const (
	fixtureProfile   = "claude-code:main"
	fixtureBootError = "fixture supervisor ends before sign-in"
)

type fixtureSession struct {
	standIn

	exited   func(int)
	signaled chan guestv1.SignalName
}

func (fixtureSession) Health(context.Context, guestv1.HealthParams) (guestv1.HealthResult, error) {
	return guestv1.HealthResult{UptimeMs: 10, ContainerdReady: new(true)}, nil
}

func (f fixtureSession) Signal(
	_ context.Context,
	params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	const code = 7

	f.signaled <- params.Signal

	f.exited(code)

	var acknowledged guestv1.SignalResult

	return acknowledged, nil
}

func TestClaimedSupervisorLifecycle(t *testing.T) {
	requireUnixFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()

	provider, instance := claimedInstance(t, time.Time{})
	provider.Sockets = "sockets"

	plan := claimedBootPlan(t, instance, provider.controlSocket(instance.Dir))
	t.Chdir(instance.Dir)
	supervisorInput(t)

	machine := newEndingVM()
	started, stopped, signaled := serveFixture(t, instance.Dir, machine, true)

	client := new(guest)
	client.dir, client.key = t.TempDir(), plan.Key
	client.socket, client.done = plan.Socket, make(chan struct{})

	err := client.ready(ctx, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	checkClaim(ctx, t, started, instance.InstanceID)
	checkRestoredSocket(ctx, t, client)

	// The test process cannot be a signal target if the stop falls back.
	remove(t, instance.Dir, processRecord)

	err = provider.Stop(ctx, instance, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	checkStopped(ctx, t, machine, stopped, signaled)
}

func checkClaim(ctx context.Context, t *testing.T, started <-chan Boot, instanceID string) {
	t.Helper()

	select {
	case got := <-started:
		if got.Claim.InstanceID != instanceID ||
			!slices.Equal(got.Receipt.Command, []string{"make"}) {
			t.Fatalf("the supervisor got a different claim: %+v", got.Claim)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func checkStopped(
	ctx context.Context,
	t *testing.T,
	machine *endingVM,
	stopped <-chan error,
	signaled <-chan guestv1.SignalName,
) {
	t.Helper()

	select {
	case err := <-stopped:
		if err != nil || !machine.destroyed.Load() {
			t.Fatalf("the VM did not stop cleanly: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	select {
	case signal := <-signaled:
		if signal != signalTerminate {
			t.Errorf("main command got %s, want TERM", signal)
		}
	default:
		t.Fatal("the main command received no signal")
	}
}

func requireUnixFixture(t *testing.T) {
	t.Helper()

	_, err := exec.LookPath("/bin/sh")
	if err != nil {
		t.Skip("the fixture needs a POSIX host with /bin/sh")
	}
}

func claimedBootPlan(t *testing.T, instance workloads.Folder, socket string) boot {
	t.Helper()

	ready, err := readDue(instance)
	if err != nil {
		t.Fatal(err)
	}

	spec, err := ready.spec()
	if err != nil {
		t.Fatal(err)
	}

	spec.ImageRef = fixtureImage

	var plan boot

	plan.Spec, plan.Assets, plan.Socket, plan.Managed = spec, t.TempDir(), socket, true
	plan.Key = make([]byte, control.KeySize)

	for _, file := range []string{"kernel", "initrd", baseDisk} {
		write(t, plan.Assets, file, "")
	}

	write(t, instance.Dir, imageSettings, "{}")

	err = errors.Join(
		os.MkdirAll(filepath.Join(plan.Assets, "oci", "blobs"), privateDir),
		PrepareDisks(plan.Assets),
		writeBoot(instance.Dir, plan),
		writeRecord(atomicfile.Writer{Fail: nil}, instance.Dir, attemptRecord,
			attempted{
				ManagedInstance: ready.intent.ManagedInstance, Boot: "fixture", Run: 1, Number: 1,
			}),
	)
	if err != nil {
		t.Fatal(err)
	}

	return plan
}

// serveFixture runs a supervisor on stand-ins. With marks, its command starts.
// Without, the guest session ends nothing and nothing marks the boot.
func serveFixture(
	t *testing.T,
	dir string,
	machine *endingVM,
	marks bool,
) (<-chan Boot, <-chan error, <-chan guestv1.SignalName) {
	t.Helper()

	stopping := newHalt()
	started, stopped := make(chan Boot, 1), make(chan error, 1)
	signaled, done := make(chan guestv1.SignalName, 1), make(chan struct{})

	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Exclusive)
	if err != nil || lock == nil {
		t.Fatal(err)

		return nil, nil, nil
	}

	supervise := func(_ context.Context, instance Boot) (Session, error) {
		instance.SignedIn()

		if marks {
			err := instance.Created()
			if err != nil {
				return nil, err
			}

			instance.Ran()
		}

		started <- instance

		guest := guestThat(func(context.Context) error {
			machine.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}

			return nil
		})

		return fixtureSession{standIn: guest, exited: instance.Exited, signaled: signaled}, nil
	}

	go func() {
		defer close(done)
		defer func() { _ = lock.Unlock() }()

		stopped <- serve(stopping, supervise, func(string) hypervisor.Driver {
			return hypervisortest.Driver{None: hypervisor.None{}, Machine: machine}
		})
	}()

	t.Cleanup(func() { stopping.force(); stopping.stop(); <-done })

	return started, stopped, signaled
}

func checkRestoredSocket(ctx context.Context, t *testing.T, client *guest) {
	t.Helper()

	err := os.Remove(client.socket)
	if err != nil {
		t.Fatal(err)
	}

	err = client.ready(ctx, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
}

func TestSupervisorHoldsWorkerSlot(t *testing.T) {
	t.Parallel()

	requireUnixFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	provider := managedProvider(t)

	lock, err := lockPastReaders(filepath.Join(provider.State, ownerLock))
	if err != nil || lock == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = lock.Unlock() }()

	life, exitLife, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = life.Close(); _ = exitLife.Close() }()

	provider.client, provider.life = &Client{Worker: "worker", Remove: false}, life

	cmd := exec.CommandContext(ctx, "/bin/cat")
	cmd.Stdin = life

	err = provider.startSupervisor(cmd, lock, profileOwner)
	if err != nil {
		t.Fatal(err)
	}

	held, heldErr := provider.HeldSlots()
	_ = exitLife.Close()

	err = cmd.Wait()
	if err != nil || heldErr != nil || !slices.Equal(held, []string{profileOwner}) {
		t.Fatalf("held slots = %v, worker error %v, process error %v", held, heldErr, err)
	}

	held, err = provider.HeldSlots()
	if err != nil || len(held) != 0 {
		t.Fatalf("held slots after exit = %v, %v", held, err)
	}
}

// bootable is a claimed instance that a provider can boot the real way, up to
// its supervisor, which the caller chooses.
func bootable(t *testing.T) (Provider, workloads.Folder) {
	t.Helper()
	requireUnixFixture(t)

	provider := managedProvider(t)
	provider.Logs, provider.Cache, provider.Sockets = t.TempDir(), t.TempDir(), t.TempDir()
	provider.VMImage = writeLocalVMArchive(t, vmimagetest.VMFiles(runtime.GOARCH))
	provider.Assets = t.TempDir()

	err := PrepareDisks(provider.Assets)
	if err != nil {
		t.Fatal(err)
	}

	intent := anIntent()
	intent.Image, intent.ImageDigest = launchImage(t, &provider)

	err = provider.Intend(intent)
	if err != nil {
		t.Fatal(err)
	}

	instance := onlyInstance(t, provider)

	answer := aReceipt(time.Time{})
	answer.Receipt.LLMProfile = fixtureProfile

	err = provider.Received(instance, answer)
	if err != nil {
		t.Fatal(err)
	}

	return provider, instance
}

func TestFailedSupervisorKeepsBootLog(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	provider, instance := bootable(t)
	provider.Binary = failingSupervisor(t)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	// Each boot goes the real way, over what the one before has left.
	for boot, cause := range []string{"", "", workloads.BootFailedReason} {
		err := provider.RunInstance(ctx, instance, 1, free)
		if !errors.Is(err, workloads.ErrStopped) {
			t.Fatalf("boot %d = %v, want %v", boot+1, err, workloads.ErrStopped)
		}

		if got := storedCause(t, instance.Dir); got != cause {
			t.Fatalf("cause after boot %d = %q, want %q", boot+1, got, cause)
		}
	}

	err := provider.RunInstance(ctx, instance, 1, free)
	if err != nil {
		t.Fatalf("after the last boot: %v", err)
	}

	log, err := os.OpenRoot(provider.Logs)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = log.Close() })

	data, err := log.ReadFile(filepath.Base(provider.failedLog(instance.Dir)))
	if err != nil || string(data) != strings.Repeat(fixtureBootError+"\n", maxBoots) {
		t.Fatalf("failure log = %q, %v", data, err)
	}
}

func TestKilledSupervisorBootsAgain(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	provider, instance := bootable(t)
	provider.Binary = scriptSupervisor(t, "echo $$ >>pids\nexec /bin/sleep 30\n")

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	for boot := 1; boot < maxBoots; boot++ {
		ended := make(chan error, 1)

		go func() { ended <- provider.RunInstance(ctx, instance, 1, free) }()

		kill(ctx, t, filepath.Join(instance.Dir, "pids"), boot)

		err := <-ended
		if !errors.Is(err, workloads.ErrStopped) {
			t.Fatalf("boot %d = %v, want %v", boot, err, workloads.ErrStopped)
		}

		wantBetweenBoots(t, onlyInstance(t, provider))
	}
}

// kill sends SIGKILL to the supervisor whose ID is line number of path.
func kill(ctx context.Context, t *testing.T, path string, number int) {
	t.Helper()

	for ctx.Err() == nil {
		data, _ := os.ReadFile(filepath.Clean(path))

		lines := strings.SplitAfter(string(data), "\n")
		if len(lines) > number {
			pid, err := strconv.Atoi(strings.TrimSpace(lines[number-1]))
			if err == nil {
				var target *os.Process

				target, err = os.FindProcess(pid)
				if err == nil {
					err = target.Kill()
				}
			}

			if err != nil {
				t.Fatal(err)
			}

			return
		}

		time.Sleep(retryDelay)
	}

	t.Fatal(ctx.Err())
}

// A supervisor whose guest never gets ready answers nothing and refuses a kill,
// so it gets ended. Otherwise no further boot could follow.
func TestSupervisorThatRefusesAKillIsEnded(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // A Unix socket's path has to be short.
	t.Setenv("HOME", t.TempDir())

	provider, instance := bootable(t)
	provider.Binary = scriptSupervisor(t, "exec /bin/sleep 30\n")
	provider.launch = 200 * time.Millisecond

	// The test listens for the script, and closes each request without an answer.
	provider.Sockets = t.TempDir()
	socket := provider.controlSocket(instance.Dir)

	err := os.MkdirAll(filepath.Dir(socket), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	silentControlSocket(t, socket, nil, nil)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	err = provider.RunInstance(ctx, instance, 1, free)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("boot = %v, want %v", err, context.DeadlineExceeded)
	}

	wantBetweenBoots(t, onlyInstance(t, provider))
}

// The supervisor answers, and its guest fails after that, before the marker.
func TestGuestFailsAfterTheFirstAnswer(t *testing.T) {
	requireUnixFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()

	provider, instance := claimedInstance(t, time.Time{})
	provider.Sockets = "sockets"

	plan := claimedBootPlan(t, instance, provider.controlSocket(instance.Dir))
	t.Chdir(instance.Dir)
	supervisorInput(t)

	machine := newEndingVM()
	_, stopped, _ := serveFixture(t, instance.Dir, machine, false)

	client := new(guest)
	client.dir, client.key = t.TempDir(), plan.Key
	client.socket, client.done = plan.Socket, make(chan struct{})

	err := client.ready(ctx, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	machine.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMFailed}

	select {
	case err = <-stopped:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	if !errors.Is(err, errVMFailed) {
		t.Fatalf("the supervisor ended with %v", err)
	}

	// The test process stands for the supervisor, and it still runs.
	remove(t, instance.Dir, processRecord)

	for onlyInstance(t, provider).Held {
		time.Sleep(retryDelay)
	}

	wantBetweenBoots(t, onlyInstance(t, provider))

	var boots launches

	err = provider.bootOnce(ctx, instance, 1, free, boots.launch)
	if err != nil || boots.count != 1 || latestBoot(t, instance.Dir).Number != 2 {
		t.Fatalf("booted %d times: %v", boots.count, err)
	}
}

// supervisorInput gives this process the boot record on its input, as a supervisor
// gets it. The caller is in the workload's folder.
func supervisorInput(t *testing.T) {
	t.Helper()

	input, err := os.Open("spec")
	if err != nil {
		t.Fatal(err)
	}

	oldInput := os.Stdin
	os.Stdin = input

	t.Cleanup(func() { os.Stdin = oldInput; _ = input.Close() })
}

// failingSupervisor is a supervisor that writes to its disks and ends before
// sign-in. It says so if a disk of an earlier boot is there.
func failingSupervisor(t *testing.T) string {
	t.Helper()

	return scriptSupervisor(t, `for disk in scratch work; do
	[ ! -e "$disk" ] || printf 'a disk of the boot before: %s\n' "$disk" >&2
	echo used >"$disk"
done
printf '%s\n' '`+fixtureBootError+`' >&2
exit 1
`)
}

// scriptSupervisor is a supervisor that runs body with sh.
func scriptSupervisor(t *testing.T, body string) string {
	t.Helper()

	dir := t.TempDir()

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	const name = "supervisor"

	err = root.WriteFile(name, []byte("#!/bin/sh\n"+body), 0o500)
	if err != nil {
		t.Fatal(err)
	}

	return filepath.Join(dir, name)
}

func launchImage(t *testing.T, provider *Provider) (string, string) {
	t.Helper()

	registry := vmimagetest.New(t)
	provider.images.fetcher.Transport = registry.Transport()

	layer := registry.Put(ocispec.MediaTypeImageLayer, vmimagetest.Tar(t, []vmimagetest.File{
		{Name: "tool", Data: "test content"},
	}))

	var image ocispec.Image

	image.OS, image.Architecture = "linux", runtime.GOARCH
	image.RootFS = ocispec.RootFS{Type: "layers", DiffIDs: []digest.Digest{layer.Digest}}

	config, err := json.Marshal(image)
	if err != nil {
		t.Fatal(err)
	}

	manifest := registry.Manifest(t, registry.Put(ocispec.MediaTypeImageConfig, config), layer)

	return registry.Host() + "/workload", manifest.Digest.String()
}

func spawnCat(t *testing.T) (*exec.Cmd, io.WriteCloser, <-chan string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "/bin/cat")

	stdin, err := cmd.StdinPipe()
	if err != nil || stdin == nil {
		t.Fatal(err)

		return cmd, stdin, nil
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil || stdout == nil {
		t.Fatal(err)

		return cmd, stdin, nil
	}

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	out := make(chan string, 1)

	go func() {
		data, _ := io.ReadAll(stdout)
		out <- string(data)
	}()

	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})

	return cmd, stdin, out
}

func assertCatAlive(t *testing.T, cmd *exec.Cmd, stdin io.WriteCloser, out <-chan string) {
	t.Helper()

	if stdin == nil {
		t.Fatal("missing stdin pipe")

		return
	}

	const marker = "still alive"

	_, err := io.WriteString(stdin, marker)
	if err != nil {
		t.Fatalf("unrelated process stopped accepting input: %v", err)
	}

	err = stdin.Close()
	if err != nil {
		t.Fatal(err)
	}

	got := <-out

	err = cmd.Wait()
	if err != nil {
		t.Fatalf("unrelated process exited abnormally: %v", err)
	}

	if got != marker {
		t.Fatalf("unrelated process output = %q, want %q", got, marker)
	}
}

func silentControlSocket(t *testing.T, path string, reply []byte, closeDone func()) {
	t.Helper()

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), unixNet, path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}

			header := make([]byte, control.KeySize+1)
			_, _ = io.ReadFull(conn, header)

			if header[control.KeySize] == graceOp {
				var grace [1]byte

				_, _ = io.ReadFull(conn, grace[:])
			}

			if len(reply) > 0 {
				_, _ = conn.Write(reply)
			}

			if closeDone != nil {
				closeDone()
			}

			_ = conn.Close()
		}
	}()
}

func TestStopStaleProcessRecord(t *testing.T) {
	t.Parallel()
	requireUnixFixture(t)

	provider, instance := claimedInstance(t, time.Time{})
	provider.Sockets = shortDir(t)

	hold(t, instance.Dir)

	var plan boot

	plan.Managed = true
	plan.Key = make([]byte, control.KeySize)
	plan.Socket = provider.controlSocket(instance.Dir)
	plan.Spec.Labels = map[string]string{idLabel: instance.WorkloadID}

	err := os.MkdirAll(filepath.Dir(plan.Socket), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	err = writeBoot(instance.Dir, plan)
	if err != nil {
		t.Fatal(err)
	}

	silentControlSocket(t, plan.Socket, nil, nil)

	cmd, stdin, out := spawnCat(t)
	write(t, instance.Dir, processRecord, strconv.Itoa(cmd.Process.Pid)+" stale\n")

	err = provider.Stop(t.Context(), instance, time.Second)
	if !errors.Is(err, workloads.ErrStopped) {
		t.Fatalf("Stop() = %v, want %v", err, workloads.ErrStopped)
	}

	assertCatAlive(t, cmd, stdin, out)
}

func TestSignalKeyMismatch(t *testing.T) {
	t.Parallel()
	requireUnixFixture(t)

	cmd, stdin, out := spawnCat(t)
	dir := t.TempDir()

	var plan boot

	plan.Key = []byte("replacement-key-0123456789abcdef")

	err := writeBoot(dir, plan)
	if err != nil {
		t.Fatal(err)
	}

	handle := new(guest)
	handle.dir = dir
	handle.key = []byte("old-handle-key-0123456789abcdef0")
	handle.child = cmd.Process
	handle.done = make(chan struct{})

	err = handle.signal(t.Context(), (*os.Process).Kill)
	if !errors.Is(err, workloads.ErrStopped) {
		t.Fatalf("mismatched key signal = %v, want %v", err, workloads.ErrStopped)
	}

	remove(t, dir, "spec")

	err = handle.signal(t.Context(), (*os.Process).Kill)
	if !errors.Is(err, workloads.ErrStopped) {
		t.Fatalf("missing spec signal = %v, want %v", err, workloads.ErrStopped)
	}

	assertCatAlive(t, cmd, stdin, out)
}

// shortFolder is a new folder with a short path, which the test's own folder doesn't have.
func shortFolder() (string, error) { return os.MkdirTemp("/tmp", "afakt-") }

// shortDir is a new folder whose sockets fit a path on macOS. Those of t.TempDir are too long there.
func shortDir(t *testing.T) string {
	t.Helper()

	dir, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

func TestStopControlReplies(t *testing.T) {
	t.Parallel()
	requireUnixFixture(t)

	t.Run("refused kill does not signal", checkRefusedKill)
	t.Run("unconfirmed shutdown returns ErrUnsaved", checkUnconfirmedShutdown)
	t.Run("acknowledged kill succeeds", checkAcknowledgedKill)
}

func checkRefusedKill(t *testing.T) {
	t.Parallel()

	cmd, stdin, out := spawnCat(t)
	dir := shortDir(t)

	var plan boot

	plan.Key = make([]byte, control.KeySize)
	plan.Socket = filepath.Join(dir, "control")

	err := writeBoot(dir, plan)
	if err != nil {
		t.Fatal(err)
	}

	silentControlSocket(t, plan.Socket, []byte{'X'}, nil)

	handle := new(guest)
	handle.dir, handle.key, handle.socket = dir, plan.Key, plan.Socket
	handle.child, handle.done = cmd.Process, make(chan struct{})

	err = handle.Kill(t.Context())
	if !errors.Is(err, workloads.ErrStopped) {
		t.Fatalf("Kill() = %v, want %v", err, workloads.ErrStopped)
	}

	assertCatAlive(t, cmd, stdin, out)
}

func checkUnconfirmedShutdown(t *testing.T) {
	t.Parallel()

	dir := shortDir(t)
	socket := filepath.Join(dir, "control")
	done := make(chan struct{})

	silentControlSocket(t, socket, []byte{'S', 'u'}, func() { close(done) })

	handle := new(guest)
	handle.dir, handle.key, handle.socket = dir, make([]byte, control.KeySize), socket
	handle.done = done

	err := handle.stop(t.Context(), 'S')
	if !errors.Is(err, workloads.ErrUnsaved) {
		t.Fatalf("stop(S) = %v, want %v", err, workloads.ErrUnsaved)
	}
}

func checkAcknowledgedKill(t *testing.T) {
	t.Parallel()

	dir := shortDir(t)
	socket := filepath.Join(dir, "control")
	done := make(chan struct{})

	silentControlSocket(t, socket, []byte{'K'}, func() { close(done) })

	handle := new(guest)
	handle.dir, handle.key, handle.socket = dir, make([]byte, control.KeySize), socket
	handle.done = done

	err := handle.Kill(t.Context())
	if err != nil {
		t.Fatalf("Kill() = %v", err)
	}
}

func TestStopEndedGuestAndMissingKey(t *testing.T) {
	t.Parallel()

	done := make(chan struct{})
	close(done)

	handle := new(guest)
	handle.done = done

	err := handle.stop(t.Context(), 'K')
	if err != nil {
		t.Fatalf("stop on ended guest = %v", err)
	}

	open := new(guest)
	open.done = make(chan struct{})

	_, err = open.connect(t.Context(), 'K')
	if !errors.Is(err, workloads.ErrStopped) {
		t.Fatalf("connect with short key = %v, want %v", err, workloads.ErrStopped)
	}
}

func TestStopWithoutBootOrHeldLock(t *testing.T) {
	t.Parallel()

	provider, instance := claimedInstance(t, time.Time{})

	err := provider.Stop(t.Context(), instance, 0)
	if err != nil {
		t.Fatalf("Stop without held lock = %v", err)
	}

	hold(t, instance.Dir)
	remove(t, instance.Dir, "spec")

	err = provider.Stop(t.Context(), instance, 0)
	if err != nil {
		t.Fatalf("Stop without boot record = %v", err)
	}
}

func TestGoneProcessRecord(t *testing.T) {
	t.Parallel()
	requireUnixFixture(t)

	cmd, stdin, out := spawnCat(t)
	dir := t.TempDir()

	write(t, dir, processRecord, "")
	assertGoneState(t, dir, true, "empty record")

	write(t, dir, processRecord, fmt.Sprintf("%d stale\n", cmd.Process.Pid))
	assertGoneState(t, dir, true, "stale record")

	err := os.Mkdir(filepath.Join(dir, bootDir), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	assertGoneState(t, dir, false, "boot dir present")
	assertCatAlive(t, cmd, stdin, out)
	assertGoneState(t, dir, false, "boot dir still present after exit")

	err = os.Remove(filepath.Join(dir, bootDir))
	if err != nil {
		t.Fatal(err)
	}

	write(t, dir, processRecord, fmt.Sprintf("%d dead\n", cmd.Process.Pid))
	assertGoneState(t, dir, true, "exited pid")
}

func assertGoneState(t *testing.T, dir string, want bool, label string) {
	t.Helper()

	isGone, err := gone(t.Context(), dir)
	if err != nil || isGone != want {
		t.Fatalf("%s: gone = %t, err = %v (want %t)", label, isGone, err, want)
	}
}
