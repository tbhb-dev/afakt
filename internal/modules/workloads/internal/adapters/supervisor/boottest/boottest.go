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
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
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
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	// The limits keep a stuck run inside Bazel's five minutes, with the console.
	vmLimit, refusalLimit, powerOffLimit = 30 * time.Second, 15 * time.Second, 5 * time.Second
	starter                              = "AFAKT_BOOT_STARTER"
)

var (
	errContainer  = errors.New("unexpected container answer from the guest")
	errWorkloadID = errors.New("host certificate has no workload ID")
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
	Host     tls.Certificate
	Create   guestv1.ContainerCreateParams
	SignedIn func()
}

// Boot is a VM that hasn't started.
type Boot struct {
	Driver  hypervisor.Driver
	Machine workloads.Machine
	Config  Config
	Console func() string
	Crashes bool
}

// NewHost makes what the ends of a boot's link hold, from an authority in memory that stands for the server's: the
// host's certificate for the workload with this ID, and the guest's boot files.
func NewHost(tb testing.TB, workloadID string) (tls.Certificate, bootfiles.Guest) {
	tb.Helper()

	const domain = "prod.example.com"

	authority := spiffetest.NewAuthority(tb, domain)
	bundle, errBundle := authority.Bundle(tb).Marshal()
	guest, errGuest := bootfiles.New(domain, bundle, workloadID)

	err := errors.Join(errBundle, errGuest)
	if err != nil {
		tb.Fatal(err)
	}

	return *authority.Workload(tb, workloadID), guest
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

// Start starts the VM, and destroys it after the test or after vmLimit.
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
		guest.End()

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

	began, guest := time.Now(), b.Start(t)

	err := guest.connect(b.Config)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("start to the guest's container: %v", time.Since(began))

	return guest
}

// Command has an ID of its own.
//
//coverage:ignore Only the cases with a real guest run commands.
func Command(args ...string) guestv1.ExecParams {
	var params guestv1.ExecParams

	params.Id = rand.Text()
	params.Command.Args, params.Command.Dir = args, new("/workspace")

	return params
}

// Begin starts a command in the held container.
//
//coverage:ignore A signed-in guest has to start the process.
func (v *VM) Begin(command guestv1.ExecParams) error {
	spec := command.Command
	cmd := guestclient.Command{Args: spec.Args, Dir: spec.Dir, Env: spec.Env}
	req := guestclient.Exec{
		Id: command.Id, Container: nil, Command: cmd,
		Tty: command.Tty, TtySize: (*guestclient.TtySize)(command.TtySize),
	}

	return checkStatus(v.session.ExecWithResponse(v.t.Context(), req))
}

// Expect runs a command in the held container, and compares how it ends.
//
//coverage:ignore Only a live guest runs commands in the container.
func (v *VM) Expect(want, input string, command guestv1.ExecParams) {
	v.t.Helper()

	err := v.Begin(command)
	if err != nil {
		v.t.Fatalf("exec %v: %v", command.Command.Args, err)
	}

	v.ExpectEnd(want, input, command.Id)
}

// ExpectEnd feeds a started command its input, and compares its output, error
// output, exit code, and error against want.
//
//coverage:ignore Its input goes to a process in a guest.
func (v *VM) ExpectEnd(want, input, taskID string) {
	v.t.Helper()

	ctx := v.t.Context()

	stdin, err := v.session.Input(ctx, taskID)
	if err != nil || stdin == nil {
		panic(fmt.Sprint("open input: ", err))
	}

	_, err = io.WriteString(stdin, input)

	err = errors.Join(err, stdin.CloseWrite(ctx))
	if err != nil {
		v.t.Fatalf("input: %v", err)
	}

	if got := readOutput(v.session.Output(ctx, taskID, 0)); got != want {
		v.t.Errorf("got %.200s, want %.200s", got, want)
	}
}

// ExpectMain starts the container's main process and compares how it ends.
//
//coverage:ignore Only a real guest starts the main process here.
func (v *VM) ExpectMain(want string) {
	v.t.Helper()

	task, ctx := "main", v.t.Context()
	start := guestclient.ContainerStart{TaskId: &task, TtySize: nil}

	err := checkStatus(v.session.StartContainerWithResponse(ctx, v.container, start))
	if err != nil {
		v.t.Fatalf("start main: %v", err)
	}

	if got := readOutput(v.session.Output(ctx, task, 0)); got != want {
		v.t.Errorf("got %.200s, want %.200s", got, want)
	}
}

// Resize gives a task's terminal a new size.
//
//coverage:ignore Only a live guest has a terminal.
func (v *VM) Resize(taskID string, size guestv1.TtySize) error {
	_, err := v.session.ResizeTaskWithResponse(v.t.Context(), taskID, guestclient.TtySize(size))

	return errors.Join(err)
}

// Signal sends a task a signal, by its name without SIG.
//
//coverage:ignore Only a live guest has processes to signal.
func (v *VM) Signal(taskID, name string) error {
	signal := guestclient.Signal{Signal: guestclient.SignalName(name)}

	_, err := v.session.SignalTaskWithResponse(v.t.Context(), taskID, signal)

	return errors.Join(err)
}

// Copy writes a task's output to out and errs, and returns its exit code.
//
//coverage:ignore Only a live guest streams a task's output.
func (v *VM) Copy(taskID string, out, errs io.Writer) (int, error) {
	stream, err := v.session.Output(v.t.Context(), taskID, 0)
	if err != nil {
		return -1, errors.Join(err)
	}

	return copyOutput(stream, nil, out, errs)
}

// MainExit waits for the container's main process, and returns its exit code.
//
//coverage:ignore Only a live guest runs a main process.
func (v *VM) MainExit() (int, error) {
	answer, err := v.session.ContainerExitWithResponse(v.t.Context(), v.container)
	if err != nil || answer == nil || answer.JSON200 == nil || answer.JSON200.Code == nil {
		return -1, errors.Join(errContainer, err)
	}

	return *answer.JSON200.Code, nil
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

// Ends checks how the VM ended, and that its guest port closed.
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

	answer, err := v.session.ShutdownWithResponse(v.t.Context(), guestclient.Shutdown{GraceMs: nil})
	if err != nil || answer == nil || answer.JSON200 == nil ||
		!slices.Contains(answer.JSON200.Saved, guestclient.SavedDiskWorkspace) {
		v.t.Fatalf("shutdown: err=%v answer=%+v", err, answer)
	}

	v.Ends(workloads.VMExit{Status: 0, Reason: workloads.VMStopped})
	v.t.Logf("save to the VM's end: %v", time.Since(began))
	v.End()
}

type eventStream interface {
	io.Closer
	Next() (guestclient.Event, error)
}

func readOutput(stream eventStream, openErr error) string {
	var out, errs strings.Builder

	code, err := copyOutput(stream, openErr, &out, &errs)

	return fmt.Sprintf("%q %q %d %v", out.String(), errs.String(), code, err)
}

func copyOutput(stream eventStream, openErr error, out, errs io.Writer) (int, error) {
	if openErr != nil || stream == nil {
		return -1, openErr
	}

	defer func() { _ = stream.Close() }()

	code := -1

	for {
		event, err := stream.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}

			return code, err
		}

		applyEvent(event, out, errs, &code)
	}
}

func applyEvent(event guestclient.Event, out, errs io.Writer, code *int) {
	switch event.Type {
	case guestclient.TaskEventTypeStdout:
		_, _ = out.Write(event.Data)
	case guestclient.TaskEventTypeStderr:
		_, _ = errs.Write(event.Data)
	case guestclient.TaskEventTypeExit:
		if event.Code != nil {
			*code = *event.Code
		}
	case guestclient.TaskEventTypeTruncated:
	}
}

func checkStatus(resp interface{ StatusCode() int }, err error) error {
	if err != nil {
		return err
	}

	if resp == nil || resp.StatusCode() != http.StatusOK {
		return errContainer
	}

	return nil
}

// connect waits for the guest to sign in, and makes its container.
//
//coverage:ignore It waits for the guest of a real machine.
func (v *VM) connect(config Config) error {
	ctx := v.t.Context()

	conn, err := v.Guest().Accept()
	if err != nil {
		return fmt.Errorf("accept guest: %w", err)
	}

	id := guestclient.Identity{Certificate: config.Host}

	session, err := guestclient.Connect(ctx, conn, id)
	if err != nil {
		return fmt.Errorf("connect guest: %w", err)
	}

	v.t.Cleanup(func() { _ = session.Close() })
	v.session = session

	if config.SignedIn != nil {
		config.SignedIn()
	}

	now := guestclient.Clock{Now: time.Now().UTC().Format(time.RFC3339Nano)}

	_, err = session.SyncClockWithResponse(ctx, now)
	if err != nil {
		return fmt.Errorf("sync clock: %w", err)
	}

	var create guestclient.ContainerCreate

	raw, err := json.Marshal(config.Create)
	if err == nil {
		err = json.Unmarshal(raw, &create)
	}

	if err != nil {
		return fmt.Errorf("encode container: %w", err)
	}

	err = checkStatus(session.CreateContainerWithResponse(ctx, create))
	if err != nil || !config.Create.Hold {
		return err
	}

	start := guestclient.ContainerStart{TaskId: nil, TtySize: nil}

	return checkStatus(session.StartContainerWithResponse(ctx, config.Create.Name, start))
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

//coverage:ignore It saves the workspace of a real guest.
func (s System) bootAndShutdown(t *testing.T) {
	boot := s.Boot(t, "")
	guest := boot.Launch(t)

	_, err := os.Stat(boot.Machine.Initrd)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the initrd with the guest's key after the sign-in: %v", err)
	}

	guest.Expect(fmt.Sprintf(`"abc\n/workspace\n1000\n%s\n" "err\n" 7 <nil>`, s.Kernel), "abc\n",
		Command("sh", "-c", "cat; pwd; id -u; uname -r | sed 's/.*-afakt-//'; "+
			"echo err >&2; echo kept >kept; exit 7"))
	guest.Stop()

	guest = s.Boot(t, boot.Disk("work"), "cat", "/workspace/kept").Launch(t)
	guest.ExpectMain(`"kept\n" "" 0 <nil>`)
	guest.Stop()
}

func workloadID(host tls.Certificate) (string, error) {
	if len(host.Certificate) == 0 {
		return "", errWorkloadID
	}

	leaf, err := x509.ParseCertificate(host.Certificate[0])
	if err != nil {
		return "", fmt.Errorf("parse host certificate: %w", err)
	}

	for _, uri := range leaf.URIs {
		if got, ok := strings.CutPrefix(uri.Path, "/workload/"); ok && got != "" {
			return got, nil
		}
	}

	return "", errWorkloadID
}

//coverage:ignore A real guest has to refuse the certificate.
func (s System) wrongCertificate(t *testing.T) {
	boot := s.Boot(t, "")

	id, err := workloadID(boot.Config.Host)
	if err != nil {
		t.Fatal(err)
	}

	host, _ := NewHost(t, id) // Of another authority.

	boot.Config.Host, boot.Config.SignedIn = host, func() { t.Error("the guest signed in") }
	guest, began := boot.Start(t), time.Now()

	err = guest.connect(boot.Config)
	if err == nil || !strings.Contains(err.Error(), "bad certificate") ||
		time.Since(began) > refusalLimit {
		t.Errorf("got %v after %v", err, time.Since(began))
	}
}

//coverage:ignore Only a guest in a machine can power off.
func (s System) closedSession(t *testing.T) {
	guest, began := s.Boot(t, "").Launch(t), time.Now()

	_ = guest.session.Close()
	guest.Ends(workloads.VMExit{Status: 0, Reason: workloads.VMStopped})

	if took := time.Since(began); took > powerOffLimit {
		t.Errorf("it took %v", took)
	}
}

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

//coverage:ignore A child process boots the machine and gets killed.
func (s System) killedStarter(t *testing.T) {
	if os.Getenv(starter) != "" {
		boot := s.Boot(t, "")
		boot.Launch(t)

		_, _ = fmt.Println("\nscratch", boot.Disk("scratch"))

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

	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()

	scratch, found := "", false
	for lines := bufio.NewScanner(out); !found && lines.Scan(); {
		t.Log("starter: " + lines.Text())

		scratch, found = strings.CutPrefix(lines.Text(), "scratch ")
	}

	if !found {
		t.Fatal("the starter booted no VM")
	}

	gone, began := s.Hold(t, child.Process.Pid, scratch), time.Now()

	_ = child.Process.Kill()

	gone(powerOffLimit)
	t.Logf("kill of the starter to every process gone: %v", time.Since(began))
}
