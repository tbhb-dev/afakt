// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

// Package boottest_test boots this build's pinned guest on a Mac: through the vz
// driver, and under a signed supervisor of this commit.
package boottest_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/supervisor/boottest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/macos/vz"
)

// errortype has to know how the type is used.
var _ error = unix.Errno(0)

const (
	signedCopy = "AFAKT_SIGNED_TEST"
	// fetchedImages tells the process that a case kills where the images are.
	fetchedImages = "AFAKT_TEST_IMAGES"
	image         = "ghcr.io/tbhb-dev/afakt-base-alpine:latest"
	limit         = 3 * time.Minute // For a fetch of the images and a boot.
)

// TestMain runs the tests in a copy of this program that may start VMs.
func TestMain(m *testing.M) {
	if os.Getenv(signedCopy) != "" {
		os.Exit(m.Run())
	}

	os.Exit(runSigned())
}

// runSigned signs the copy with the entitlements of the signed supervisor.
func runSigned() int {
	ctx := context.Background()

	dir, err := os.MkdirTemp("", "signed")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	self, plist := filepath.Join(dir, "boottest"), filepath.Join(dir, "plist")
	program, err := os.ReadFile(os.Args[0])

	err = errors.Join(err, os.WriteFile(self, program, 0o700),
		exec.CommandContext(ctx, "/usr/bin/codesign", "-d", "--xml", "--entitlements", plist,
			os.Getenv("AFAKT_SUPERVISOR")).Run())
	if err == nil {
		err = exec.CommandContext(ctx, "/usr/bin/codesign", "-f", "-s", "-",
			"--entitlements", plist, self).Run()
	}

	if err != nil {
		panic(fmt.Sprint("sign a copy of the tests: ", err))
	}

	child := exec.CommandContext(ctx, self, os.Args[1:]...)
	child.Env = append(os.Environ(), signedCopy+"=1")
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	_ = child.Run()

	return child.ProcessState.ExitCode()
}

// guestImages is a folder with the pinned VM image and the workload's image.
type guestImages struct {
	dir  string
	disk imagedisk.Image
}

func fetch(t *testing.T) guestImages {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	dir := os.Getenv(fetchedImages)
	if dir == "" {
		dir = t.TempDir()

		var fetcher vmimage.Fetcher

		fetcher.Cache = filepath.Join(dir, "cache")
		pin, err := vmimage.Pinned("arm64")
		_, _, errVM := fetcher.Archive(ctx, pin, "arm64", dir)
		fetcher.Published = true
		_, errImage := fetcher.Image(ctx, image, "arm64", filepath.Join(dir, "oci"))

		check(t, errors.Join(err, errVM, errImage))
	}

	var disk imagedisk.Image

	cache, err := imagedisk.Open(filepath.Join(dir, "images"))
	if err == nil {
		disk, err = cache.Image(ctx, filepath.Join(dir, "oci"), "arm64", "")
	}

	check(t, err)

	return guestImages{dir: dir, disk: disk}
}

// setup is a machine with fresh disks, and the driver that starts it. Without a
// workspace disk in work, the guest formats a new one.
func (g guestImages) setup(t *testing.T, work string, command ...string) boottest.Boot {
	t.Helper()

	const workSize, scratchSize = 1 << 28, 1 << 29

	dir, firstBoot := t.TempDir(), ""
	base, signed := filepath.Join(g.dir, "base"), filepath.Join(dir, "initrd.signed")
	scratch := filepath.Join(dir, "scratch")

	if work == "" {
		work, firstBoot = filepath.Join(dir, "work"), vmprovider.FirstBoot
		check(t, errors.Join(os.WriteFile(work, nil, 0o600), os.Truncate(work, workSize)))
	}

	host, credentials, err := bootfiles.New("workload_01boottest")
	check(t, errors.Join(err, os.WriteFile(scratch, nil, 0o600), os.Truncate(scratch, scratchSize),
		credentials.WriteInitrd(filepath.Join(g.dir, "initrd"), signed)))

	info, err := os.Stat(base)
	if err != nil || info == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("measure the base disk: ", err))
	}

	console := new(bytes.Buffer)

	return boottest.Boot{
		Driver: vz.Driver{Console: console}, Console: console.String, Crashes: false,
		Config: boottest.Config{
			Host: host, Create: g.disk.Container(command),
			SignedIn: func() { check(t, bootfiles.DiscardInitrd(signed)) },
		},
		Machine: workloads.Machine{
			Kernel: filepath.Join(g.dir, "kernel"), Initrd: signed, VCPUs: 2,
			MemoryBytes: 1 << 30, GuestPort: 29174,
			CommandLine: fmt.Sprintf("panic=1 afakt.base=%d afakt.scratch=%d afakt.work=%d "+
				"afakt.packs=none afakt.scratch.blank=1", info.Size(), scratchSize, workSize) +
				firstBoot,
			Disks: []workloads.Disk{
				{Name: "base", Path: base, ReadOnly: true},
				{Name: "scratch", Path: scratch, ReadOnly: false},
				{Name: "work", Path: work, ReadOnly: false},
				{Name: "image", Path: g.disk.Disk, ReadOnly: true},
			},
		},
	}
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// vmProcess finds the process in which macOS runs the VM that holds disk.
func vmProcess(t *testing.T, disk string) int {
	t.Helper()

	//nolint:gosec // A file in the test's own folder.
	holders, err := exec.CommandContext(t.Context(), "/usr/sbin/lsof", "-t", "--", disk).Output()
	check(t, err)

	for _, field := range strings.Fields(string(holders)) {
		//nolint:gosec // A PID from lsof.
		name, err := exec.CommandContext(t.Context(), "/bin/ps", "-o", "comm=", "-p", field).Output()
		if err == nil && strings.Contains(string(name), "com.apple.Virtualization.VirtualMachine") {
			pid, err := strconv.Atoi(field)
			check(t, err)

			return pid
		}
	}

	t.Fatalf("no process runs the VM of %s: %q", disk, holders)

	return 0
}

// eventually fails unless done says yes within wait.
func eventually(t *testing.T, wait time.Duration, what string, done func() bool) {
	t.Helper()

	for began := time.Now(); !done(); time.Sleep(time.Millisecond) {
		if time.Since(began) > wait {
			t.Fatalf("after %v, %s", wait, what)
		}
	}
}

func ended(pid int) bool { return errors.Is(unix.Kill(pid, 0), unix.ESRCH) }

// hold finds the process of a VM. macOS ends it with the VM.
func hold(t *testing.T, _ int, scratch string) func(wait time.Duration) {
	t.Helper()

	pid := vmProcess(t, scratch)

	return func(wait time.Duration) {
		eventually(t, wait, "the VM's process runs", func() bool { return ended(pid) })
	}
}

// TestBoot has the shared cases, and what a guest on a Mac has: only block,
// entropy and socket devices, and commands that end when their input does.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestBoot(t *testing.T) {
	images := fetch(t)
	t.Setenv(fetchedImages, images.dir)
	boottest.Run(t, boottest.System{Boot: images.setup, Hold: hold, Kernel: "vz-arm64"})

	t.Run("DevicesAndEmptyInput", func(t *testing.T) {
		boot := images.setup(t, "")
		boot.Driver = vz.Driver{} // As the supervisor starts it, without a console.
		guest := boot.Launch(t)
		guest.Expect(`"0x0002\n0x0002\n0x0002\n0x0002\n0x0004\n0x0013\n" "" 0 <nil>`, "",
			boottest.Command("sh", "-c", "cat /sys/bus/virtio/devices/*/device | sort"))

		for range 100 {
			guest.Expect(`"" "" 0 <nil>`, "", boottest.Command("cat"))
		}

		guest.Stop()
	})
}

// supervised is an instance under a supervisor of this commit.
type supervised struct {
	provider    vmprovider.Provider
	folder      workloads.Folder
	root, proxy string
}

func (s supervised) file(name string) string { return filepath.Join(s.folder.Dir, name) }

// now is what the worker reads of the instance's folder.
func (s supervised) now(t *testing.T) workloads.Folder {
	t.Helper()

	found := s.provider.Instances(t.Context())
	if len(found.Instances) != 1 {
		t.Fatalf("instances: %+v", found)
	}

	return found.Instances[0]
}

// credentialLink serves the credentials of an instance that has none, as the
// server does on link.sock.
func credentialLink(t *testing.T, path string) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", path)
	check(t, err)

	server := new(http.Server)
	server.Protocols = new(http.Protocols)
	server.Protocols.SetUnencryptedHTTP2(true)
	server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"credentials":[]}`)
	})

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })
}

// sandbox installs the signed supervisor and its proxy in root, and returns the
// program that runs the supervisor under a profile that lets it execute only
// itself and the proxy. The proxy's path comes second.
func sandbox(t *testing.T, root string) (string, string) {
	t.Helper()

	programs := []string{
		filepath.Join(root, "afakt-workload-next"),
		filepath.Join(root, "afakt-workload-proxy-next"),
	}

	for i, source := range []string{os.Getenv("AFAKT_SUPERVISOR"), os.Getenv("AFAKT_PROXY")} {
		program, err := os.ReadFile(source) //nolint:gosec // Bazel names the built program.
		check(t, errors.Join(err, os.WriteFile(programs[i], program, 0o700)))
	}

	profile := fmt.Sprintf("(version 1)(allow default)(deny process-exec*)"+
		"(allow process-exec (literal %q) (literal %q))", programs[0], programs[1])

	// The profile is in force: a shell under it can't even be executed.
	//nolint:gosec // Fixed arguments around the test's own profile.
	err := exec.CommandContext(t.Context(), "/usr/bin/sandbox-exec", "-p", profile,
		"/bin/sh", "-c", ":").Run()
	if err == nil {
		t.Fatal("the profile allowed another program")
	}

	// sandbox-exec execs the supervisor, which keeps its process and descriptors.
	wrapper := filepath.Join(root, "sandboxed")
	script := "#!/bin/sh\nexec /usr/bin/sandbox-exec -p '" + profile + "' " + programs[0] + "\n"
	//nolint:gosec // A wrapper in the test's folder.
	check(t, os.WriteFile(wrapper, []byte(script), 0o700))

	return wrapper, programs[1]
}

// start boots an instance whose main process runs script, as a worker does.
func start(t *testing.T, script string) supervised {
	t.Helper()

	// Unix socket paths are short, and the sandbox profile names real ones.
	root, err := os.MkdirTemp("/private/tmp", "vz") //nolint:usetesting // t.TempDir is too long.
	check(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })

	s := supervised{root: root}
	s.provider.Binary, s.proxy = sandbox(t, root)
	s.provider.Assets, s.provider.State = filepath.Join(root, "assets"), filepath.Join(root, "state")
	s.provider.Cache, s.provider.Logs = filepath.Join(root, "cache"), filepath.Join(root, "logs")
	s.provider.Sockets, s.provider.Link = filepath.Join(root, "run"), filepath.Join(root, "link")
	s.provider.Managed = true

	credentialLink(t, s.provider.Link)
	check(t, errors.Join(os.Mkdir(s.provider.Assets, 0o700),
		vmprovider.PrepareDisks(s.provider.Assets)))

	var intent workloads.Intent

	intent.InstanceID = "workload_instance_01kc000000e008000000000001"
	intent.WorkerID, intent.WorkloadID = "worker_01kc000000e0080000000000", "boottest"
	intent.Run, intent.Reservation = 1, 1
	intent.Image, intent.Memory, intent.VCPUs = "alpine", "1GiB", 2
	intent.WorkspaceBytes, intent.ScratchBytes = workloads.MinDiskSize, workloads.MinDiskSize
	check(t, s.provider.Intend(intent))
	s.folder = s.now(t)

	var answer workloads.ClaimAnswer

	answer.Receipt.Control, answer.Receipt.Run, answer.Receipt.ClaimedAt = 1, 1, time.Now()
	answer.Receipt.Command = []string{"sh", "-c", script}
	check(t, s.provider.Received(s.folder, answer))

	access := workloadapitest.Serve(t, http.NotFoundHandler())

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	t.Cleanup(func() { _ = s.provider.Stop(context.Background(), s.folder, 1, 0) })

	err = s.provider.RunInstance(ctx, s.folder, 1, func(context.Context) bool { return true },
		func(context.Context) (handover.Access, error) { return access, nil })
	if err != nil {
		t.Fatal("boot: ", err)
	}

	return s
}

// A P-256 private key in PKCS#8, as the host makes the keys of a boot, has these
// bytes after its first three.
const keyStart = "\x02\x01\x00\x30\x13\x06\x07\x2a\x86\x48\xce\x3d\x02\x01" +
	"\x06\x08\x2a\x86\x48\xce\x3d\x03\x01\x07"

// keyForms returns what to search for: those bytes as they are, and in the base64
// of PEM or JSON. It fails unless both are in a key that the host makes.
func keyForms(t *testing.T) []string {
	t.Helper()

	identity, _, err := bootfiles.New("workload_01boottest")
	check(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(identity.Certificate.PrivateKey)
	check(t, err)

	forms := []string{keyStart, base64.StdEncoding.EncodeToString([]byte(keyStart))}
	text := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: der}))

	if !strings.Contains(string(der), forms[0]) || !strings.Contains(text, forms[1]) {
		t.Fatal("the search doesn't find the host's own kind of key")
	}

	return forms
}

// holding lists the files below root that contain text, blocks of disks included.
func holding(t *testing.T, root, text string) []string {
	t.Helper()

	var found []string

	check(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}

		data, err := os.ReadFile(path) //nolint:gosec // A file in the test's own folder.
		if bytes.Contains(data, []byte(text)) {
			found = append(found, path)
		}

		return err
	}))

	return found
}

// noKeys fails if a file of the host for the instance, or a disk that the guest
// writes to, has a private key. The same search finds the marker that the main
// process wrote to both disks.
func (s supervised) noKeys(t *testing.T) {
	t.Helper()

	for _, folder := range []string{s.provider.State, s.provider.Logs} {
		for _, key := range keyForms(t) {
			if found := holding(t, folder, key); found != nil {
				t.Errorf("a private key is in %v", found)
			}
		}
	}

	marked := holding(t, s.folder.Dir, "marker-of-the-guest")
	for _, disk := range []string{s.file("work"), s.file("scratch")} {
		if !slices.Contains(marked, disk) {
			t.Errorf("the search didn't find the marker on %s: %v", disk, marked)
		}
	}
}

// mark writes the marker to the workspace and to the scratch disk, and says so.
const mark = "echo marker-of-the-guest >/workspace/m; echo marker-of-the-guest >/tmp/m; " +
	"sync; echo written; exec sleep 60"

func (s supervised) awaitMark(t *testing.T) {
	t.Helper()

	eventually(t, time.Minute, "the main process wrote nothing", func() bool {
		data, _ := os.ReadFile(s.file("stdout"))

		return string(data) == "written\n"
	})
}

// A signed and sandboxed supervisor boots. Its boot files are gone after the
// sign-in, it refuses a stop without its key, and no private key of the boot is
// on the host's disks or on the guest's.
//
// Requirement 01mb5g7rrjfxnay8mda9m4xajn: the guest gets no private key.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestSandboxedSupervisor(t *testing.T) {
	s := start(t, mark)
	s.awaitMark(t)

	_, err := os.Stat(s.file("boot/initrd.signed"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the host's initramfs after the sign-in: %v", err)
	}

	socket := filepath.Join(s.provider.Sockets, filepath.Base(s.folder.Dir), "control")
	for _, request := range []string{"T", strings.Repeat("x", 32) + "T"} {
		conn, err := new(net.Dialer).DialContext(t.Context(), "unix", socket)
		if err != nil || conn == nil {
			panic(fmt.Sprint("dial the supervisor: ", err))
		}

		check(t, conn.SetDeadline(time.Now().Add(3*time.Second)))
		_, err = io.WriteString(conn, request)
		check(t, err)

		// Closing with unread bytes can reset the connection instead of ending it.
		reply, err := io.ReadAll(conn)
		if len(reply) != 0 || err != nil && !errors.Is(err, unix.ECONNRESET) {
			t.Errorf("a stop with %d bytes got %q, %v", len(request), reply, err)
		}

		check(t, conn.Close())
	}

	if !s.now(t).Held {
		t.Fatal("the supervisor ended without its key")
	}

	check(t, s.provider.Stop(t.Context(), s.folder, 1, 0))
	eventually(t, time.Minute, "the supervisor runs", func() bool { return s.now(t).Gone })
	s.noKeys(t)
}

// A killed supervisor takes its VM and its proxy along. The worker then sees the
// instance as gone, without boot files and without an exit code that nobody saw.
//
// Requirement 01map5ckk4e5vr6h86maqdzkr2, killed, while a command runs.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestSupervisorCrash(t *testing.T) {
	s := start(t, mark)
	s.awaitMark(t)

	data, err := os.ReadFile(s.file("pid"))
	check(t, err)
	pid, err := strconv.Atoi(string(data))
	check(t, err)

	proxies := func() bool {
		//nolint:gosec // The test's own program.
		return exec.CommandContext(t.Context(), "/usr/bin/pgrep", "-f", s.proxy).Run() == nil
	}
	if !proxies() {
		t.Fatal("no proxy runs")
	}

	vm := vmProcess(t, s.file("scratch"))

	check(t, unix.Kill(pid, unix.SIGKILL))
	eventually(t, time.Second, "the VM's process runs", func() bool { return ended(vm) })
	eventually(t, 5*time.Second, "the proxy runs", func() bool { return !proxies() })
	eventually(t, 5*time.Second, "the instance isn't gone", func() bool { return s.now(t).Gone })

	folder := s.now(t)
	_, err = os.Stat(s.file("boot"))

	if folder.Held || folder.ExitCode != nil || !folder.Marker || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after the crash: %+v, boot files: %v", folder, err)
	}

	s.noKeys(t)
}
