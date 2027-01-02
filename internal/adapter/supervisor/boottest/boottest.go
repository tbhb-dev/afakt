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
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	// The limits keep a stuck run inside Bazel's five minutes, with the console.
	vmLimit                     = 30 * time.Second // One VM, from its start to its end.
	refusalLimit, powerOffLimit = 15 * time.Second, 5 * time.Second

	// starter is set in the process that killedStarter kills.
	starter = "AFAKT_BOOT_STARTER"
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

// Boot is a VM that hasn't started.
type Boot struct {
	Driver  hypervisor.Driver
	Machine workload.Machine
	Config  supervisor.Config
	Console func() string // What the guest has written there.
	Crashes bool          // Its kernel is meant to crash.
}

// VM is a running VM. Launch signs its guest in.
type VM struct {
	hypervisor.VM

	Exits chan int // The main process's exit code.

	t       *testing.T
	session *supervisor.Guest
	router  *control.Router
}

// Disk returns the path of the machine's disk with this name.
func (b Boot) Disk(name string) string {
	return b.Machine.Disks[slices.IndexFunc(b.Machine.Disks, func(disk workload.Disk) bool {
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

	guest := &VM{VM: running, Exits: make(chan int, 1), t: t, session: nil, router: nil}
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

// Call sends one request to the router, as a client of the control socket.
//
//coverage:ignore Only a guest that has signed in can answer.
func (v *VM) Call(method string, params any) (*control.Stream, error) {
	near, far := net.Pipe()
	go v.router.Serve(v.t.Context(), far)

	err := control.Call(v.t.Context(), near, method, params, nil)

	return control.NewStream(near), err
}

// Command has an ID of its own.
//
//coverage:ignore Only the cases with a real guest run commands.
func Command(args ...string) guestv1.ExecParams {
	var params guestv1.ExecParams

	params.Id, params.Tunnel = rand.Text(), control.TunnelIDs()
	params.Command.Args, params.Command.Dir = args, new("/workspace")

	return params
}

// Begin starts a process with exec or attach.
//
//coverage:ignore The process runs in the container of a real guest.
func (v *VM) Begin(method string, params any) *control.Stream {
	v.t.Helper()

	stream, err := v.Call(method, params)
	if err != nil || stream == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("start a process: ", err))
	}

	return stream
}

// Expect runs a command, and compares how it ends.
func (v *VM) Expect(want, input string, command guestv1.ExecParams) {
	v.t.Helper()
	v.ExpectEnd(want, input, v.Begin("exec", command))
}

// ExpectMain starts the main process.
func (v *VM) ExpectMain(want string) {
	v.t.Helper()
	//nolint:exhaustruct_v5 // no _meta
	params := guestv1.AttachParams{TaskId: "main", Tunnel: *control.TunnelIDs()}
	v.ExpectEnd(want, "", v.Begin("attach", params))
}

// ExpectEnd sends a process its input, and compares its output, its error output, its
// exit code, and the error.
//
//coverage:ignore A process in a real guest writes the output.
func (v *VM) ExpectEnd(want, input string, stream *control.Stream) {
	v.t.Helper()

	var out, errs strings.Builder

	_, _ = stream.Write([]byte(input))
	_ = stream.CloseWrite()
	code, err := stream.Copy(&out, &errs)
	_ = stream.Close()

	if got := fmt.Sprintf("%q %q %d %v", out.String(), errs.String(), code, err); got != want {
		v.t.Errorf("got %.200s, want %.200s", got, want)
	}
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
func (v *VM) Ends(want workload.VMExit) {
	v.t.Helper()

	select {
	case exit := <-v.Exited():
		if exit != want && (exit.Reason != want.Reason || want.Reason != workload.VMDestroyed) {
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

	err := v.session.Save(v.t.Context())
	if err != nil {
		v.t.Fatal(err)
	}

	v.Ends(workload.VMExit{Status: 0, Reason: workload.VMStopped})
	v.t.Logf("save to the VM's end: %v", time.Since(began))
	v.End()
}

// connect waits for the guest to sign in, and makes its container. A main process
// waits for ExpectMain.
//
//coverage:ignore It waits for the guest of a real machine.
func (v *VM) connect(config supervisor.Config) error {
	config.Exited = func(code int) { v.Exits <- code }
	if !config.Create.Hold {
		config.OnAttach = func() bool { return true }
	}

	session, err := supervisor.Start(v.t.Context(), v.Guest(), config)
	if err != nil {
		return err
	}

	v.t.Cleanup(session.Close)
	v.session = session
	v.router, err = control.NewRouter(session, slog.Default())

	return err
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
		Command("sh", "-c", "cat; pwd; id -u; uname -r | sed 's/.*-afakt-//'; "+
			"echo err >&2; echo kept >kept; exit 7"))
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

	host, _, err := guestconn.New()
	if err != nil {
		t.Fatal(err)
	}

	boot.Config.Host, boot.Config.SignedIn = host, func() { t.Error("the guest signed in") }
	guest, began := boot.Start(t), time.Now()

	err = guest.connect(boot.Config)
	if err == nil || !strings.Contains(err.Error(), "refused each other's certificates") ||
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

	guest.session.Close()
	guest.Ends(workload.VMExit{Status: 0, Reason: workload.VMStopped})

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
	guest.Ends(workload.VMExit{Status: 0, Reason: workload.VMDestroyed})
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
