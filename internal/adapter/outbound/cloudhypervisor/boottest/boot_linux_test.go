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

func TestMain(m *testing.M) {
	if dir := os.Getenv(starterDir); dir != "" {
		err := starter(dir)
		fmt.Println(err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

// input reads a setting. A missing one fails the test.
func input(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("set %s", name)
	}

	return filepath.Abs(value)
}

type machineFiles struct {
	dir, oci, image string
	driver          *cloudhypervisor.Driver
	machine         workload.Machine
}

func copyFile(source, dest string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}

	_, err = io.Copy(out, in)

	return errors.Join(err, out.Close())
}

func sparse(path string, size int64) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}

	return errors.Join(file.Truncate(size), file.Close())
}

// prepare copies the published files and makes fresh disks in dir.
func prepare(dir string) (machineFiles, error) {
	files := machineFiles{dir: dir}
	paths := map[string]string{}

	for _, name := range []string{
		"AFAKT_CLOUD_HYPERVISOR", "AFAKT_LAUNCHER", "AFAKT_VM_BASE", "AFAKT_OCI",
	} {
		value, err := input(name)
		if err != nil {
			return files, err
		}

		paths[name] = value
	}

	files.oci = paths["AFAKT_OCI"]

	index, err := os.ReadFile(filepath.Join(files.oci, "index.json"))
	if err != nil {
		return files, err
	}

	var layout struct {
		Manifests []struct{ Digest string }
	}

	err = json.Unmarshal(index, &layout)
	if err != nil || len(layout.Manifests) != 1 {
		return files, fmt.Errorf("the image layout needs one manifest: %w", err)
	}

	files.image = "alpine@" + layout.Manifests[0].Digest

	for _, name := range []string{"kernel", "initrd", "base"} {
		err = copyFile(filepath.Join(paths["AFAKT_VM_BASE"], name), filepath.Join(dir, name))
		if err != nil {
			return files, err
		}
	}

	scratch, work := filepath.Join(dir, "scratch"), filepath.Join(dir, "workspace")

	err = errors.Join(sparse(scratch, scratchSize), sparse(work, workSize))
	if err != nil {
		return files, err
	}

	output, err := exec.Command("/usr/sbin/mkfs.ext4", "-qF", work).CombinedOutput()
	if err != nil {
		return files, fmt.Errorf("mkfs.ext4: %s: %w", output, err)
	}

	info, err := os.Stat(filepath.Join(dir, "base"))
	if err != nil {
		return files, err
	}

	files.driver = cloudhypervisor.New(
		paths["AFAKT_CLOUD_HYPERVISOR"], paths["AFAKT_LAUNCHER"], dir)
	files.machine = workload.Machine{
		Kernel: filepath.Join(dir, "kernel"), Initrd: filepath.Join(dir, "initrd"),
		CommandLine: fmt.Sprintf("panic=1 afakt.base=%d afakt.scratch=%d afakt.work=%d",
			info.Size(), scratchSize, workSize),
		VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort,
		Disks: []workload.Disk{
			{Name: "base", Path: filepath.Join(dir, "base"), ReadOnly: true},
			{Name: "scratch", Path: scratch},
			{Name: "work", Path: work},
		},
	}

	return files, nil
}

// mirror serves the image layout to the guest, as the supervisor does.
func (f machineFiles) mirror(conn net.Conn, operation string, _ rpc.Request) error {
	if operation != "Mirror" {
		return workload.ErrUnsupported
	}

	req, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return err
	}
	defer func() { _ = req.Body.Close() }()

	response := &http.Response{
		StatusCode: http.StatusOK, ProtoMajor: 1, ProtoMinor: 1, Close: true,
		Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader("{}")),
		ContentLength: 2,
	}

	if req.URL.Path != "/v2/" {
		hash := filepath.Base(req.URL.Path)

		blob, openErr := os.Open(filepath.Join(f.oci, "blobs/sha256", strings.TrimPrefix(hash, "sha256:")))
		if openErr != nil {
			return openErr
		}
		defer func() { _ = blob.Close() }()

		info, statErr := blob.Stat()
		if statErr != nil {
			return statErr
		}

		kind := "application/octet-stream"
		if strings.Contains(req.URL.Path, "/manifests/") {
			kind = "application/vnd.oci.image.manifest.v1+json"
		}

		response.Header.Set("Content-Type", kind)
		response.Header.Set("Docker-Content-Digest", hash)
		response.Body, response.ContentLength = blob, info.Size()
	}

	return response.Write(conn)
}

// boot starts the VM and returns once the guest has answered its first call.
func (f machineFiles) boot(ctx context.Context) (port.VM, rpc.Session, error) {
	var session rpc.Session

	vm, err := f.driver.Start(ctx, f.machine)
	if err != nil || vm == nil {
		return nil, session, err
	}

	fail := func(err error) (port.VM, rpc.Session, error) {
		return nil, session, errors.Join(err, vm.Destroy(ctx))
	}

	listener, ok := vm.Guest().(*net.UnixListener)
	if !ok {
		return fail(errors.New("not a Unix listener"))
	}

	err = listener.SetDeadline(time.Now().Add(bootLimit))
	if err != nil {
		return fail(err)
	}

	conn, err := listener.Accept()
	if err != nil {
		return fail(fmt.Errorf("the guest didn't connect: %w", err))
	}

	session, err = rpc.New(conn, false)
	if err != nil {
		return fail(err)
	}

	go func() { _ = session.Serve(f.mirror) }()

	_, err = call(session, "Health", rpc.Request{})
	if err != nil {
		return fail(err)
	}

	return vm, session, nil
}

// call sends one request and collects the output until the guest is done.
func call(session rpc.Session, operation string, req rpc.Request) (string, error) {
	conn, err := session.Call(operation, req, bootLimit)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()

	var output strings.Builder

	for {
		frame, err := rpc.Read(conn)
		if err != nil {
			return output.String(), fmt.Errorf("%s: %w", operation, err)
		}

		switch frame.Kind {
		case "done":
			return output.String(), nil
		case "exit":
			if string(frame.Data) != "0" {
				return output.String(), fmt.Errorf("%s: exit %s", operation, frame.Data)
			}

			return output.String(), nil
		case "stdout", "stderr":
			output.Write(frame.Data)
		default:
			return output.String(), fmt.Errorf("%s: %s: %s", operation, frame.Kind, frame.Data)
		}
	}
}

// command runs one command in the guest's container.
func (f machineFiles) command(session rpc.Session) (string, error) {
	req := rpc.Request{Image: f.image, Unix: time.Now().Unix()}

	for _, operation := range []string{"SyncClock", "EnsureImage"} {
		_, err := call(session, operation, req)
		if err != nil {
			return "", err
		}
	}

	req.Command.Args = []string{"sleep", "infinity"}

	job, err := session.Call("RunContainer", req, time.Hour)
	if err != nil {
		return "", err
	}

	go func() { _, _ = io.Copy(io.Discard, job); _ = job.Close() }()

	for i := range 200 {
		probe := rpc.Request{ID: "run-" + strconv.Itoa(i)}
		probe.Command.Args = []string{"uname", "-r"}

		output, err := call(session, "Exec", probe)
		if err == nil {
			return strings.TrimSpace(output), nil
		}

		time.Sleep(50 * time.Millisecond)
	}

	return "", errors.New("the container didn't start")
}

// processes lists the running descendants of pid.
func processes(pid int) []int {
	lists, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", pid))

	var found []int

	for _, list := range lists {
		data, _ := os.ReadFile(list)
		for _, field := range strings.Fields(string(data)) {
			child, err := strconv.Atoi(field)
			if err == nil {
				found = append(append(found, child), processes(child)...)
			}
		}
	}

	return found
}

// hold opens a pidfd for each process, which stays valid if its ID is reused.
func hold(t *testing.T, pids []int) []int {
	t.Helper()

	var held []int

	for _, pid := range pids {
		fd, err := unix.PidfdOpen(pid, 0)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = unix.Close(fd) })
		held = append(held, fd)
	}

	return held
}

// exited waits up to limit for every process.
func exited(held []int, limit time.Duration) bool {
	deadline := time.Now().Add(limit)

	for _, fd := range held {
		poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}

		for {
			count, err := unix.Poll(poll, int(max(0, time.Until(deadline).Milliseconds())))
			if errors.Is(err, unix.EINTR) {
				continue
			}

			if err != nil || count != 1 {
				return false
			}

			break
		}
	}

	return true
}

func noSockets(t *testing.T, dir string) {
	t.Helper()

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type()&fs.ModeSocket != 0 {
			t.Errorf("socket left: %s", path)
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

type times map[string][]time.Duration

func (s times) report(t *testing.T) {
	t.Helper()

	for name, values := range s {
		slices.Sort(values)
		t.Logf("%s: %d runs, min %v, median %v, max %v", name, len(values),
			values[0].Round(time.Millisecond), values[len(values)/2].Round(time.Millisecond),
			values[len(values)-1].Round(time.Millisecond))
	}
}

func newMachine(t *testing.T) machineFiles {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "ch-boot")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	files, err := prepare(dir)
	if err != nil {
		t.Fatal(err)
	}

	return files
}

// booted boots a VM and fails the test with its console if it can't.
func booted(t *testing.T, files machineFiles) (port.VM, rpc.Session) {
	t.Helper()

	vm, session, err := files.boot(t.Context())
	if err != nil || vm == nil {
		console, _ := os.ReadFile(filepath.Join(files.dir, "console"))
		t.Fatalf("boot: %v\n%s", err, console)
		panic("unreachable") // nilaway doesn't know that Fatalf ends the test.
	}

	t.Cleanup(func() { _ = vm.Destroy(context.Background()) })

	return vm, session
}

func TestRunAndPowerOff(t *testing.T) {
	took := times{}
	defer took.report(t)

	for run := range runs {
		files := newMachine(t)
		began := time.Now()
		vm, session := booted(t, files)
		took["start to first answer"] = append(took["start to first answer"], time.Since(began))
		held := hold(t, processes(os.Getpid()))

		began = time.Now()

		release, err := files.command(session)
		if err != nil || !strings.HasSuffix(release, "-afakt-virtio-amd64") {
			t.Fatalf("run %d: uname -r = %q, %v", run, release, err)
		}

		took["image and command"] = append(took["image and command"], time.Since(began))
		began = time.Now()

		// The guest syncs its disks and powers itself off.
		err = session.Shutdown(func() {})
		if err != nil {
			t.Fatalf("run %d: shutdown: %v", run, err)
		}

		select {
		case exit := <-vm.Exited():
			if exit != (workload.VMExit{Status: 0, Reason: workload.VMStopped}) {
				t.Fatalf("run %d: exit = %+v", run, exit)
			}
		case <-time.After(bootLimit):
			t.Fatalf("run %d: the VM didn't end", run)
		}

		took["poweroff to end"] = append(took["poweroff to end"], time.Since(began))

		if len(held) == 0 || !exited(held, 0) {
			t.Fatalf("run %d: %d processes held, not all ended", run, len(held))
		}

		noSockets(t, files.dir)
		t.Logf("run %d: %s", run, release)
	}
}

func TestDestroyRunning(t *testing.T) {
	took := times{}
	defer took.report(t)

	for run := range runs {
		files := newMachine(t)
		vm, _ := booted(t, files)
		held := hold(t, processes(os.Getpid()))
		began := time.Now()

		err := vm.Destroy(t.Context())
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}

		took["destroy"] = append(took["destroy"], time.Since(began))

		if len(held) == 0 || !exited(held, 0) {
			t.Fatalf("run %d: %d processes held, not all ended", run, len(held))
		}

		if exit := <-vm.Exited(); exit.Reason != workload.VMDestroyed {
			t.Fatalf("run %d: exit = %+v", run, exit)
		}

		noSockets(t, files.dir)
	}
}

// starter boots a VM, says so and waits to be killed.
func starter(dir string) error {
	files, err := prepare(dir)
	if err != nil {
		return err
	}

	_, _, err = files.boot(context.Background())
	if err != nil {
		return err
	}

	fmt.Println("ready")
	time.Sleep(time.Hour)

	return errors.New("not killed")
}

func TestKillStarter(t *testing.T) {
	took := times{}
	defer took.report(t)

	for run := range runs {
		dir, err := os.MkdirTemp("/tmp", "ch-boot")
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = os.RemoveAll(dir) })

		child := exec.CommandContext(t.Context(), os.Args[0])
		child.Env = append(os.Environ(), starterDir+"="+dir)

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

		if len(held) < 2 || !exited(held, 10*time.Second) {
			t.Fatalf("run %d: %d processes held, not all ended", run, len(held))
		}

		took["kill of the starter to VM gone"] = append(
			took["kill of the starter to VM gone"], time.Since(began))

		_ = child.Wait()
	}
}
