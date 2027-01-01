// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package boottest boots real guests, and has the cases that are the same for each
// hypervisor. A hypervisor's own test passes its System to Run, and keeps the cases
// that only it has.
package boottest

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

const (
	// The limits keep a stuck run inside Bazel's five minutes, with the console.
	vmLimit                     = 30 * time.Second // One VM, from its start to its end.
	refusalLimit, powerOffLimit = 15 * time.Second, 5 * time.Second

	// starter is set in the process that killedStarter kills.
	starter = "AFAKT_BOOT_STARTER"
)

var (
	errContainer = errors.New("unexpected container answer from the guest")
	errSave      = errors.New("the guest did not confirm the workspace save")
)

// System is what differs between the hypervisors.
type System struct {
	// Boot makes the files of a new VM. It gets the workspace disk of an earlier VM, or
	// a new one if work is empty. Without a command, its container is held open.
	Boot func(t *testing.T, work string, command ...string) Boot
	// Hold finds the processes that run a VM, by the process that started it and by its
	// scratch disk. The result waits until they're gone.
	Hold func(t *testing.T, starter int, scratch string) func(limit time.Duration)
	// Kernel is the end of its guest's kernel release.
	Kernel string
}

// Config is what the host needs to sign a guest in and create its container.
type Config struct {
	Host     bootfiles.Identity
	Create   guestv1.ContainerCreateParams
	SignedIn func()
}

// Boot is a VM that hasn't started.
type Boot struct {
	Driver  hypervisor.Driver
	Machine workloads.Machine
	Config  Config
	Console func() string // What the guest has written there.
	Crashes bool          // Its kernel is meant to crash.
}

// VM is a running VM. Launch signs its guest in.
type VM struct {
	hypervisor.VM

	t         *testing.T
	session   *guestclient.Session
	container string
}

// Disk returns the path of the machine's disk with this name.
func (b Boot) Disk(name string) string {
	return b.Machine.Disks[slices.IndexFunc(b.Machine.Disks, func(disk workloads.Disk) bool {
		return disk.Name == name
	})].Path
}

// Start starts the VM, and destroys it after the test or after vmLimit, which fails
// whatever still waits for the guest. A failed test shows the console. A kernel that
// crashed fails the test, because a second start can work and hide that.
//
//coverage:ignore Its driver needs a computer that runs virtual machines.
func (b Boot) Start(t *testing.T) *VM {
	t.Helper()

	running, err := b.Driver.Start(t.Context(), b.Machine)
	if err != nil || running == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprintf("start: %v\n%s", err, b.Console()))
	}

	guest := &VM{VM: running, t: t, session: nil, container: b.Config.Create.Name}
	watchdog := time.AfterFunc(vmLimit, func() {
		t.Errorf("the VM lasted more than %v", vmLimit)
		guest.End()
	})

	t.Cleanup(func() {
		watchdog.Stop()
		guest.End() // The console is whole after this.

		if died := strings.Contains(b.Console(), "Kernel panic"); t.Failed() || died != b.Crashes {
			t.Errorf("the guest's kernel crashed: %v, its console:\n%.65536s", died, b.Console())
		}
	})

	return guest
}

// Launch starts the VM, signs its guest in, and has it make the container.
//
//coverage:ignore Without a virtual machine, no guest signs in here.
func (b Boot) Launch(t *testing.T) *VM {
	t.Helper()

	began := time.Now()
	guest := b.Start(t)

	err := guest.connect(b.Config)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("start to the guest's container: %v", time.Since(began))

	return guest
}

// Expect runs a command in the held container, feeds its input, and compares
// its output, error output, exit code, and error against want.
//
//coverage:ignore Only a live guest runs commands in the container.
func (v *VM) Expect(want, input string, args ...string) {
	v.t.Helper()

	taskID, ctx := rand.Text(), v.t.Context()

	answer, err := v.session.ExecWithResponse(ctx, guestclient.Exec{
		Id: taskID, Container: nil, Tty: nil, TtySize: nil,
		Command: guestclient.Command{Args: args, Dir: new("/workspace"), Env: nil},
	})
	if err != nil || answer == nil || answer.JSON200 == nil || !answer.JSON200.Started {
		v.t.Fatalf("exec %v: %v", args, err)
	}

	stdin, err := v.session.Input(ctx, taskID)
	if err != nil || stdin == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("open input: ", err))
	}

	if input != "" {
		_, err = stdin.Write([]byte(input))
	}

	if err == nil {
		err = stdin.CloseWrite(ctx)
	}

	if err != nil {
		v.t.Fatalf("input: %v", err)
	}

	v.expectOutput(want, taskID)
}

// ExpectMain starts the container's main process and compares how it ends.
//
//coverage:ignore Only a real guest starts the main process here.
func (v *VM) ExpectMain(want string) {
	v.t.Helper()

	task := "main"

	started, err := v.session.StartContainerWithResponse(
		v.t.Context(), v.container, guestclient.ContainerStart{TaskId: &task, TtySize: nil},
	)
	if err != nil || started == nil || started.JSON200 == nil || !started.JSON200.Started {
		v.t.Fatalf("start main: %v", err)
	}

	v.expectOutput(want, task)
}

// End destroys the VM. After its end, this reports what giving back its files failed at.
//
//coverage:ignore Its driver ends the processes of a real machine.
func (v *VM) End() {
	v.t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), refusalLimit)
	defer cancel()

	err := v.Destroy(ctx)
	if err != nil {
		v.t.Errorf("destroy: %v", err)
	}
}

// Ends checks how the VM ended, and that its guest port closed. The status of a
// destroyed one depends on the hypervisor.
//
//coverage:ignore Only a driver with a real machine reports its end.
func (v *VM) Ends(want workloads.VMExit) {
	v.t.Helper()

	select {
	case exit := <-v.Exited():
		if exit != want && (exit.Reason != want.Reason || want.Reason != workloads.VMDestroyed) {
			v.t.Fatalf("exit = %+v, want %+v", exit, want)
		}
	case <-time.After(vmLimit):
		v.t.Fatal("the VM didn't end")
	}

	_, err := v.Guest().Accept()
	if !errors.Is(err, net.ErrClosed) {
		v.t.Fatalf("accept after the VM's end: %v", err)
	}
}

// Stop saves the workspace, after which the VM ends by itself.
//
//coverage:ignore A real guest saves its disk and powers off.
func (v *VM) Stop() {
	v.t.Helper()

	began := time.Now()

	answer, err := v.session.ShutdownWithResponse(
		v.t.Context(), guestclient.Shutdown{GraceMs: nil},
	)
	if err != nil {
		v.t.Fatal(err)
	}

	if answer == nil || answer.JSON200 == nil ||
		!slices.Contains(answer.JSON200.Saved, guestclient.SavedDiskWorkspace) {
		v.t.Fatal(errSave)
	}

	v.Ends(workloads.VMExit{Status: 0, Reason: workloads.VMStopped})
	v.t.Logf("save to the VM's end: %v", time.Since(began))
	v.End()
}

// expectOutput reads a task's output to its end and compares it with want.
func (v *VM) expectOutput(want, id string) {
	v.t.Helper()

	stream, err := v.session.Output(v.t.Context(), id, 0)
	if err != nil || stream == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("open output: ", err))
	}

	defer func() { _ = stream.Close() }()

	out, errs, code, err := readOutput(stream)
	if got := fmt.Sprintf("%q %q %d %v", out, errs, code, err); got != want {
		v.t.Errorf("got %.200s, want %.200s", got, want)
	}
}

type eventReader interface {
	Next() (guestclient.Event, error)
}

func readOutput(stream eventReader) (string, string, int, error) {
	var out, errs strings.Builder

	code := -1

	for {
		event, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return out.String(), errs.String(), code, nil
		}

		if err != nil {
			return out.String(), errs.String(), code, err
		}

		switch event.Type {
		case guestclient.TaskEventTypeStdout:
			_, _ = out.Write(event.Data)
		case guestclient.TaskEventTypeStderr:
			_, _ = errs.Write(event.Data)
		case guestclient.TaskEventTypeExit:
			if event.Code != nil {
				code = *event.Code
			}
		case guestclient.TaskEventTypeTruncated:
		}
	}
}

// connect waits for the guest to sign in, and makes its container. A held
// container starts here; one with a main process waits for ExpectMain.
//
//coverage:ignore It waits for the guest of a real machine.
func (v *VM) connect(config Config) error {
	ctx := v.t.Context()

	conn, err := v.Guest().Accept()
	if err != nil {
		return fmt.Errorf("accept guest: %w", err)
	}

	session, err := guestclient.Connect(
		ctx, conn, guestclient.Identity{Certificate: config.Host.Certificate},
	)
	if err != nil {
		return fmt.Errorf("connect guest: %w", err)
	}

	v.t.Cleanup(func() { _ = session.Close() })
	v.session = session

	if config.SignedIn != nil {
		config.SignedIn()
	}

	_, err = session.SyncClockWithResponse(
		ctx, guestclient.Clock{Now: time.Now().UTC().Format(time.RFC3339Nano)},
	)
	if err != nil {
		return fmt.Errorf("sync clock: %w", err)
	}

	err = checkCreated(session.CreateContainerWithResponse(ctx, createParams(config.Create)))
	if err != nil || !config.Create.Hold {
		return err
	}

	return checkStarted(session.StartContainerWithResponse(
		ctx, config.Create.Name, guestclient.ContainerStart{TaskId: nil, TtySize: nil},
	))
}

func checkCreated(resp *guestclient.CreateContainerResponse, err error) error {
	if err != nil {
		return fmt.Errorf("create container: %w", err)
	}

	if resp == nil || resp.JSON200 == nil {
		return errContainer
	}

	return nil
}

func checkStarted(resp *guestclient.StartContainerResponse, err error) error {
	if err != nil {
		return fmt.Errorf("start container: %w", err)
	}

	if resp == nil || resp.JSON200 == nil || !resp.JSON200.Started {
		return errContainer
	}

	return nil
}

func createParams(params guestv1.ContainerCreateParams) guestclient.ContainerCreate {
	security := guestclient.Security{
		Exec: guestclient.TaskSecurity{
			Landlock: guestclient.LandlockRules(params.Security.Exec.Landlock),
		},
		Main: nil,
	}
	if params.Security.Main != nil {
		security.Main = &guestclient.TaskSecurity{
			Landlock: guestclient.LandlockRules(params.Security.Main.Landlock),
		}
	}

	return guestclient.ContainerCreate{
		Name: params.Name, Disk: params.Disk, Digest: params.Digest,
		Names: params.Names, Args: params.Args, Env: params.Env, ImageEnv: params.ImageEnv,
		User: params.User, Security: security, WorkingDir: params.WorkingDir,
		CaCertificate: params.CaCertificate, Hold: params.Hold,
		Tty: params.Tty, Stdin: params.Stdin,
	}
}

// Run runs each case that the hypervisors share.
//
//coverage:ignore Each of its cases boots a real guest.
func Run(t *testing.T, system System) {
	t.Helper()
	t.Run("BootAndShutdown", system.bootAndShutdown)
	t.Run("WrongCertificate", system.wrongCertificate)
	t.Run("ClosedSession", system.closedSession)
	t.Run("Destroy", system.destroy)
	t.Run("KilledStarter", system.killedStarter)
}

// The second boot has the first one's workspace. Its main process prints a file
// of that.
//
//coverage:ignore It saves the workspace of a real guest.
func (s System) bootAndShutdown(t *testing.T) {
	boot := s.Boot(t, "")
	guest := boot.Launch(t)

	_, err := os.Stat(boot.Machine.Initrd)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the initrd with the guest's key after the sign-in: %v", err)
	}

	guest.Expect(fmt.Sprintf(`"abc\n/workspace\n1000\n%s\n" "err\n" 7 <nil>`, s.Kernel), "abc\n",
		"sh", "-c", "cat; pwd; id -u; uname -r | sed 's/.*-afakt-//'; "+
			"echo err >&2; echo kept >kept; exit 7")
	guest.Stop()

	guest = s.Boot(t, boot.Disk("work"), "cat", "/workspace/kept").Launch(t)
	guest.ExpectMain(`"kept\n" "" 0 <nil>`)
	guest.Stop()
}

// The guest has the certificates of another boot.
//
//coverage:ignore A real guest has to refuse the certificate.
func (s System) wrongCertificate(t *testing.T) {
	boot := s.Boot(t, "")

	host, _, err := bootfiles.New("wrong-boot")
	if err != nil {
		t.Fatal(err)
	}

	boot.Config.Host, boot.Config.SignedIn = host, func() { t.Error("the guest signed in") }
	guest, began := boot.Start(t), time.Now()

	err = guest.connect(boot.Config)
	if err == nil || !strings.Contains(err.Error(), "bad certificate") ||
		time.Since(began) > refusalLimit {
		t.Errorf("got %v after %v", err, time.Since(began))
	}
}

// The guest powers itself off once its session is over.
//
//coverage:ignore Only a guest in a machine can power off.
func (s System) closedSession(t *testing.T) {
	guest := s.Boot(t, "").Launch(t)
	began := time.Now()

	_ = guest.session.Close()
	guest.Ends(workloads.VMExit{Status: 0, Reason: workloads.VMStopped})

	if took := time.Since(began); took > powerOffLimit {
		t.Errorf("it took %v", took)
	}
}

// Nothing of the VM is left when Destroy returns. The second covers the last
// process's exit.
//
//coverage:ignore It forces a real virtual machine to stop.
func (s System) destroy(t *testing.T) {
	boot := s.Boot(t, "")
	guest := boot.Launch(t)
	gone, began := s.Hold(t, os.Getpid(), boot.Disk("scratch")), time.Now()

	guest.End()
	gone(time.Second)
	t.Logf("destroy: %v", time.Since(began))
	guest.Ends(workloads.VMExit{Status: 0, Reason: workloads.VMDestroyed})
}

// A VM ends with the process that started it, which is this test again, in a child.
//
//coverage:ignore A child process boots the machine and gets killed.
func (s System) killedStarter(t *testing.T) {
	if os.Getenv(starter) != "" {
		boot := s.Boot(t, "")
		boot.Launch(t)

		_, _ = fmt.Println("\nscratch", boot.Disk("scratch")) // The parent reads it.

		time.Sleep(vmLimit) // go-testing-024: a real VM runs until the parent kills this.

		return
	}

	only := "-test.run=^" + strings.ReplaceAll(t.Name(), "/", "$/^") + "$"
	//nolint:gosec // This test binary.
	child := exec.CommandContext(t.Context(), os.Args[0], only, "-test.v")

	child.Env, child.Stderr = append(os.Environ(), starter+"=1"), os.Stderr

	out, err := child.StdoutPipe()
	if err == nil {
		err = child.Start()
	}

	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = child.Wait() }()
	defer func() { _ = child.Process.Kill() }()

	scratch, found := "", false
	for lines := bufio.NewScanner(out); !found && lines.Scan(); {
		t.Log("starter: " + lines.Text())

		scratch, found = strings.CutPrefix(lines.Text(), "scratch ")
	}

	if !found {
		t.Fatal("the starter booted no VM")
	}

	gone, began := s.Hold(t, child.Process.Pid, scratch), time.Now()

	_ = child.Process.Kill() // If it fails, the VM stays.

	gone(powerOffLimit)
	t.Logf("kill of the starter to every process gone: %v", time.Since(began))
}
