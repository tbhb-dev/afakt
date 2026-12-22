// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package boottest_test boots the published guest with a real Cloud Hypervisor.
package boottest_test

import (
	"bufio"
	"context"
	"encoding/json"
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

	"go.tbhb.dev/afakt/internal/adapter/outbound/cloudhypervisor"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	starterDir = "AFAKT_TEST_STARTER"
	guestPort  = 29173 // The port that the published guest dials.
	bootLimit  = time.Minute
	runs       = 20

	memory      = 1 << 30
	scratchSize = 1 << 29
	workSize    = 1 << 28
)

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

var errCall = errors.New("the guest refused")

type bed struct {
	dir, oci, image string
	driver          *cloudhypervisor.Driver
	machine         workload.Machine
}

// input reads a setting. A missing one fails the test.
func input(t *testing.T, name string) string {
	t.Helper()

	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("set %s", name)
	}

	path, err := filepath.Abs(value)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func copyFile(t *testing.T, source, dest string) {
	t.Helper()

	data, err := os.ReadFile(source) //nolint:gosec // The published guest, as given.
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // The test's own folder.
	err = os.WriteFile(dest, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func sparse(t *testing.T, path string, size int64) {
	t.Helper()

	err := os.WriteFile(path, nil, 0o600) //nolint:gosec // The test's own folder.
	if err == nil {
		err = os.Truncate(path, size)
	}

	if err != nil {
		t.Fatal(err)
	}
}

func imageRef(t *testing.T, layout string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(layout, "index.json")) //nolint:gosec // As given.
	if err != nil {
		t.Fatal(err)
	}

	var index struct {
		Manifests []struct {
			Digest string `json:"digest"`
		} `json:"manifests"`
	}

	err = json.Unmarshal(data, &index)
	if err != nil || len(index.Manifests) != 1 {
		t.Fatalf("the image layout needs one manifest: %v", err)
	}

	return "alpine@" + index.Manifests[0].Digest
}

// prepare copies the published files and makes fresh disks in dir.
func prepare(t *testing.T, dir string) bed {
	t.Helper()

	published, layout := input(t, "AFAKT_VM_BASE"), input(t, "AFAKT_OCI")
	for _, name := range []string{"kernel", "initrd", "base"} {
		copyFile(t, filepath.Join(published, name), filepath.Join(dir, name))
	}

	base := filepath.Join(dir, "base")
	scratch, work := filepath.Join(dir, "scratch"), filepath.Join(dir, "workspace")
	sparse(t, scratch, scratchSize)
	sparse(t, work, workSize)

	//nolint:gosec // A file in the test's own folder.
	output, err := exec.CommandContext(t.Context(), "/usr/sbin/mkfs.ext4", "-qF", work).
		CombinedOutput()
	if err != nil {
		t.Fatalf("mkfs.ext4: %s: %v", output, err)
	}

	info, err := os.Stat(base) //nolint:gosec // The test's own folder.
	if err != nil || info == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("measure the base disk: ", err))
	}

	return bed{
		dir: dir, oci: layout, image: imageRef(t, layout),
		driver: cloudhypervisor.New(
			input(t, "AFAKT_CLOUD_HYPERVISOR"), input(t, "AFAKT_LAUNCHER"), dir,
		),
		machine: workload.Machine{
			Kernel: filepath.Join(dir, "kernel"), Initrd: filepath.Join(dir, "initrd"),
			CommandLine: fmt.Sprintf("panic=1 afakt.base=%d afakt.scratch=%d afakt.work=%d",
				info.Size(), scratchSize, workSize),
			VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort,
			Disks: []workload.Disk{
				{Name: "base", Path: base, ReadOnly: true},
				{Name: "scratch", Path: scratch, ReadOnly: false},
				{Name: "work", Path: work, ReadOnly: false},
			},
		},
	}
}

// mirror serves the image layout to the guest, as the supervisor does.
func (b bed) mirror(conn net.Conn, operation string, _ rpc.Request) error {
	if operation != "Mirror" {
		return workload.ErrUnsupported
	}

	req, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return fmt.Errorf("read the request: %w", err)
	}
	defer func() { _ = req.Body.Close() }()

	const head = "HTTP/1.1 200 OK\r\nConnection: close\r\n"

	if req.URL.Path == "/v2/" {
		_, err = io.WriteString(conn, head+"Content-Length: 2\r\n\r\n{}")
		if err != nil {
			return fmt.Errorf("answer: %w", err)
		}

		return nil
	}

	return b.sendBlob(conn, req)
}

// sendBlob answers a request for one blob of the layout.
func (b bed) sendBlob(conn net.Conn, req *http.Request) error {
	const head = "HTTP/1.1 200 OK\r\nConnection: close\r\n"

	hash := filepath.Base(req.URL.Path)

	blob, err := os.Open(filepath.Join(b.oci, "blobs/sha256", strings.TrimPrefix(hash, "sha256:")))
	if err != nil {
		return fmt.Errorf("open a blob: %w", err)
	}
	defer func() { _ = blob.Close() }()

	info, err := blob.Stat()
	if err != nil {
		return fmt.Errorf("measure a blob: %w", err)
	}

	kind := "application/octet-stream"
	if strings.Contains(req.URL.Path, "/manifests/") {
		kind = "application/vnd.oci.image.manifest.v1+json"
	}

	_, err = fmt.Fprintf(conn, "%sContent-Type: %s\r\nDocker-Content-Digest: %s\r\n"+
		"Content-Length: %d\r\n\r\n", head, kind, hash, info.Size())
	if err == nil && req.Method != http.MethodHead {
		_, err = io.Copy(conn, blob)
	}

	if err != nil {
		return fmt.Errorf("send a blob: %w", err)
	}

	return nil
}

// boot starts the VM and returns once the guest has answered its first call.
//
//nolint:ireturn // The driver returns the VM port.
func (b bed) boot(t *testing.T) (port.VM, rpc.Session) {
	t.Helper()

	running, err := b.driver.Start(t.Context(), b.machine)
	if err != nil || running == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("start: ", err))
	}

	t.Cleanup(func() { _ = running.Destroy(context.Background()) })

	// The console says why a guest failed.
	t.Cleanup(func() {
		if t.Failed() {
			data, _ := os.ReadFile(filepath.Join(b.dir, "console")) //nolint:gosec // Ours.
			t.Logf("console:\n%s", data)
		}
	})

	listener, ok := running.Guest().(*net.UnixListener)
	if !ok {
		t.Fatal("not a Unix listener")
	}

	err = listener.SetDeadline(time.Now().Add(bootLimit))
	if err != nil {
		t.Fatal(err)
	}

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("the guest didn't connect: %v", err)
	}

	session, err := rpc.New(conn, false)
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = session.Serve(b.mirror) }()

	var empty rpc.Request

	_, err = call(session, "Health", empty)
	if err != nil {
		t.Fatal(err)
	}

	return running, session
}

// call sends one request and collects the output until the guest is done.
func call(session rpc.Session, operation string, req rpc.Request) (string, error) {
	conn, err := session.Call(operation, req, bootLimit)
	if err != nil {
		return "", fmt.Errorf("%s: %w", operation, err)
	}
	defer func() { _ = conn.Close() }()

	var output strings.Builder

	for {
		frame, err := rpc.Read(conn)
		if err != nil {
			return output.String(), fmt.Errorf("%s: %w", operation, err)
		}

		switch {
		case frame.Kind == "done", frame.Kind == "exit" && string(frame.Data) == "0":
			return output.String(), nil
		case frame.Kind == "stdout", frame.Kind == "stderr":
			output.Write(frame.Data)
		default:
			return output.String(), fmt.Errorf("%w %s: %s: %s",
				errCall, operation, frame.Kind, frame.Data)
		}
	}
}

// command runs one command in a container in the guest.
func (b bed) command(t *testing.T, session rpc.Session) string {
	t.Helper()

	var req rpc.Request

	req.Image, req.Unix = b.image, time.Now().Unix()
	for _, operation := range []string{"SyncClock", "EnsureImage"} {
		_, err := call(session, operation, req)
		if err != nil {
			t.Fatal(err)
		}
	}

	req.Command.Args = []string{"sleep", "infinity"}

	job, err := session.Call("RunContainer", req, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	go func() { _, _ = io.Copy(io.Discard, job); _ = job.Close() }()

	// The container starts after RunContainer returns, so retry.
	for i := range 200 {
		var probe rpc.Request

		probe.ID, probe.Command.Args = "run-"+strconv.Itoa(i), []string{"uname", "-r"}

		var output string

		output, err = call(session, "Exec", probe)
		if err == nil {
			return strings.TrimSpace(output)
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatalf("the container didn't start: %v", err)

	return ""
}

// processes lists the running descendants of pid.
func processes(pid int) []int {
	lists, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", pid))

	var found []int

	for _, list := range lists {
		data, _ := os.ReadFile(list) //nolint:gosec // A proc file.
		for field := range strings.FieldsSeq(string(data)) {
			child, err := strconv.Atoi(field)
			if err == nil {
				found = append(append(found, child), processes(child)...)
			}
		}
	}

	return found
}

// hold opens a pidfd for each process, which stays valid if its ID is reused.
func hold(t *testing.T, pids []int) []unix.PollFd {
	t.Helper()

	held := make([]unix.PollFd, 0, len(pids))

	for _, pid := range pids {
		pidfd, err := unix.PidfdOpen(pid, 0)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = unix.Close(pidfd) })
		//nolint:gosec // A descriptor fits in 32 bits.
		held = append(held, unix.PollFd{Fd: int32(pidfd), Events: unix.POLLIN, Revents: 0})
	}

	return held
}

// exited waits up to limit for every process. There must be at least one.
func exited(held []unix.PollFd, limit time.Duration) bool {
	deadline := time.Now().Add(limit)

	for i := range held {
		for {
			wait := int(max(0, time.Until(deadline).Milliseconds()))

			count, err := unix.Poll(held[i:i+1], wait)
			if errors.Is(err, unix.EINTR) {
				continue
			}

			if err != nil || count != 1 {
				return false
			}

			break
		}
	}

	return len(held) > 0
}

func noSockets(t *testing.T, dir string) {
	t.Helper()

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk: %w", err)
		}

		if entry.Type()&fs.ModeSocket != 0 {
			t.Errorf("socket left: %s", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type times []time.Duration

func (s times) report(t *testing.T, name string) {
	t.Helper()

	if len(s) == 0 {
		return
	}

	slices.Sort(s)
	t.Logf("%s: %d runs, min %v, median %v, max %v", name, len(s),
		s[0].Round(time.Millisecond), s[len(s)/2].Round(time.Millisecond),
		s[len(s)-1].Round(time.Millisecond))
}

// testDir has a short path, because Unix socket paths are limited.
func testDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "ch-boot") //nolint:usetesting // t.TempDir is too long.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

//nolint:paralleltest // Timed boots run one at a time.
func TestRunAndPowerOff(t *testing.T) {
	boots, commands, poweroffs := make(times, 0, runs), make(times, 0, runs), make(times, 0, runs)

	for run := range runs {
		host := prepare(t, testDir(t))
		began := time.Now()
		running, session := host.boot(t)

		boots = append(boots, time.Since(began))
		held := hold(t, processes(os.Getpid()))

		began = time.Now()

		release := host.command(t, session)
		if !strings.HasSuffix(release, "-afakt-virtio-amd64") {
			t.Fatalf("run %d: uname -r = %q", run, release)
		}

		commands = append(commands, time.Since(began))
		began = time.Now()

		// The guest syncs its disks and powers itself off.
		err := session.Shutdown(func() {})
		if err != nil {
			t.Fatalf("run %d: shutdown: %v", run, err)
		}

		select {
		case exit := <-running.Exited():
			want := workload.VMExit{Status: 0, Reason: workload.VMStopped}
			if exit != want {
				t.Fatalf("run %d: exit = %+v", run, exit)
			}
		case <-time.After(bootLimit):
			t.Fatalf("run %d: the VM didn't end", run)
		}

		poweroffs = append(poweroffs, time.Since(began))

		if !exited(held, 0) {
			t.Fatalf("run %d: %d processes held, not all ended", run, len(held))
		}

		noSockets(t, host.dir)
		t.Logf("run %d: the command said %s", run, release)
	}

	boots.report(t, "start to the guest's first answer")
	commands.report(t, "image and command")
	poweroffs.report(t, "poweroff to the VM's end")
}

//nolint:paralleltest // Timed boots run one at a time.
func TestDestroyRunning(t *testing.T) {
	destroys := make(times, 0, runs)

	for run := range runs {
		host := prepare(t, testDir(t))
		running, _ := host.boot(t)
		held := hold(t, processes(os.Getpid()))
		began := time.Now()

		err := running.Destroy(t.Context())
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}

		destroys = append(destroys, time.Since(began))

		if !exited(held, 0) {
			t.Fatalf("run %d: %d processes held, not all ended", run, len(held))
		}

		if exit := <-running.Exited(); exit.Reason != workload.VMDestroyed {
			t.Fatalf("run %d: exit = %+v", run, exit)
		}

		noSockets(t, host.dir)
	}

	destroys.report(t, "destroy")
}

// TestStarter is the program that TestKillStarter kills.
//
//nolint:paralleltest // It runs alone in its own process.
func TestStarter(t *testing.T) {
	dir := os.Getenv(starterDir)
	if dir == "" {
		return
	}

	host := prepare(t, dir)
	host.boot(t)

	_, err := fmt.Println("ready") // The parent reads it.
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(time.Hour)
}

//nolint:paralleltest // Timed boots run one at a time.
func TestKillStarter(t *testing.T) {
	kills := make(times, 0, runs)

	for run := range runs {
		//nolint:gosec // This test binary.
		child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestStarter$")
		child.Env = append(os.Environ(), starterDir+"="+testDir(t))

		out, err := child.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}

		err = child.Start()
		if err != nil {
			t.Fatal(err)
		}

		line, err := bufio.NewReader(out).ReadString('\n')
		if err != nil || line != "ready\n" {
			t.Fatalf("run %d: starter said %q, %v", run, line, err)
		}

		held := hold(t, processes(child.Process.Pid))
		began := time.Now()

		err = child.Process.Kill()
		if err != nil {
			t.Fatal(err)
		}

		// bubblewrap, its first process in the namespace and Cloud Hypervisor.
		if len(held) < 3 || !exited(held, 10*time.Second) {
			t.Fatalf("run %d: %d processes held, not all ended", run, len(held))
		}

		kills = append(kills, time.Since(began))
		_ = child.Wait()
	}

	kills.report(t, "kill of the starter to every process gone")
}
