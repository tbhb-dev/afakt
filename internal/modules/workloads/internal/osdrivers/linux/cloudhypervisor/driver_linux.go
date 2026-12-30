// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/vmsandbox"
	"go.tbhb.dev/afakt/internal/platform/capture"
)

const (
	consoleName  = "console"
	consoleLimit = 1 << 20
	tailLimit    = 2048
	privateFile  = 0o600

	startLimit = 10 * time.Second
	startPoll  = 5 * time.Millisecond

	// The shell's offset for the exit status of a signaled process.
	signalStatus = 128
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

var errStart = errors.New("cloud-hypervisor didn't start")

// Driver starts one VM at a time in its own folder.
//
// If this process is killed, the VM ends, but its sockets and links stay in the
// folder's ro, disks and run, and Start fails on them. Start can't tell them
// from those of a running VM, so whoever owns the folder removes the three once
// this process has died, before the next Start there.
type Driver struct {
	program, launcher, dir string
	host                   host
}

// New returns a driver for one VM. program is the absolute path of a static
// Cloud Hypervisor, and launcher is a static afakt-workload. The VM's folders
// and console file go in dir, which must exist and share a file system with the
// machine's files. Its path must be short enough for a Unix socket below it.
func New(program, launcher, dir string) *Driver {
	return &Driver{
		program: program, launcher: launcher, dir: dir,
		host: host{kvm: "/dev/kvm", sandbox: vmsandbox.CheckHost},
	}
}

// Name names the VMM.
func (*Driver) Name() string { return "cloud-hypervisor" }

// CheckHost returns nil if this computer has what a VM needs. Otherwise its
// error wraps ErrUnavailable and names what is missing. It changes nothing.
func (d *Driver) CheckHost(ctx context.Context) error {
	return d.host.check(ctx, d.program, d.launcher)
}

// Start checks what CheckHost does, and boots machine in the launcher's sandbox.
// Start returns once
// Cloud Hypervisor runs, before the guest has connected. The VM ends if this
// process dies.
//
//nolint:ireturn // Start has to match hypervisor.Driver, also for Cloud Hypervisor.
func (d *Driver) Start(ctx context.Context, machine workloads.Machine) (hypervisor.VM, error) {
	err := d.CheckHost(ctx)
	if err != nil {
		return nil, err
	}

	made, err := newFolder(d.dir, machine)
	if err != nil {
		return nil, err
	}

	running, err := d.launch(ctx, made, machine)
	if err != nil {
		return nil, errors.Join(err, made.remove())
	}

	err = running.awaitAPI(ctx)
	if err != nil {
		// A process that left the group can hold the console open for good.
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), startLimit)
		defer cancel()

		return nil, errors.Join(err, running.Destroy(end))
	}

	return running, nil
}

// launch listens where the guest connects and then starts the launcher. A
// failure leaves no process.
func (d *Driver) launch(ctx context.Context, made folder, machine workloads.Machine) (*vm, error) {
	// Cloud Hypervisor forwards the guest's connection to this socket.
	path := fmt.Sprintf("%s_%d", filepath.Join(made.run, vsockName), machine.GuestPort)

	listener, err := new(net.ListenConfig).Listen(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen for the guest at %q (%d bytes, limit 107): %w",
			path, len(path), err)
	}

	console, err := os.OpenFile(filepath.Join(made.root, consoleName),
		os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW, privateFile)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open the console file: %w", err), listener.Close())
	}

	args := append([]string{"launch-hypervisor", d.program, made.images, made.disks, made.run},
		hypervisorArgs(machine)...)

	//nolint:gosec,noctx // Trusted paths. The VM outlives the context of Start.
	command := exec.Command(d.launcher, args...)
	command.Env = []string{} // A nil list would pass on this process's variables.

	// Not a file, so that Wait also waits for every process that holds the pipe.
	output := capture.Limit(console, consoleLimit)
	command.Stdout, command.Stderr = output, output
	command.SysProcAttr = new(syscall.SysProcAttr)
	// The group holds what bubblewrap starts before it ties itself to its parent.
	command.SysProcAttr.Setpgid = true
	command.SysProcAttr.Pdeathsig = syscall.SIGKILL

	running := &vm{
		files: made, listener: listener, command: command, console: console,
		exited: make(chan workloads.VMExit, 1), done: make(chan struct{}),
		init: atomic.Pointer[os.File]{}, destroyed: atomic.Bool{}, status: 0, cleanup: nil,
	}
	started := make(chan error)

	go running.run(started)

	err = <-started
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start the launcher: %w", err),
			listener.Close(), console.Close())
	}

	return running, nil
}

type vm struct {
	files     folder
	listener  net.Listener
	command   *exec.Cmd
	console   *os.File
	exited    chan workloads.VMExit
	done      chan struct{} // Closed once nothing of the VM is left.
	init      atomic.Pointer[os.File]
	destroyed atomic.Bool

	// Set before done closes.
	status  int
	cleanup error
}

// Guest is where the guest connects.
func (v *vm) Guest() net.Listener { return v.listener }

// Exited delivers one value once the VM has ended.
func (v *vm) Exited() <-chan workloads.VMExit { return v.exited }

// Destroy kills the VM and waits until no process and no socket of it is left.
func (v *vm) Destroy(ctx context.Context) error {
	select {
	case <-v.done:
	default:
		v.destroyed.Store(true)
		_ = v.hold() // Without it, only the pipe shows that the VM has ended.
		// It fails only if the launcher ended just now. run kills its group.
		_ = v.command.Process.Kill()
	}

	select {
	case <-v.done:
		return v.cleanup
	case <-ctx.Done():
		return fmt.Errorf("destroy the VM: %w", ctx.Err())
	}
}

// run starts the launcher and waits for it on one thread. Linux ties the
// parent-death signal to the starting thread, so a thread that ended early
// would take the VM with it.
func (v *vm) run(started chan<- error) {
	// Never unlocked: the thread ends with this goroutine.
	runtime.LockOSThread()

	err := v.command.Start()
	started <- err

	if err != nil {
		return
	}

	// The launcher, which has become bubblewrap, keeps its number until Wait
	// collects it. So kill what's left of its group first: after Wait, another
	// process could have the number.
	pid := v.command.Process.Pid
	for errors.Is(unix.Waitid(unix.P_PID, pid, nil, unix.WEXITED|unix.WNOWAIT, nil), unix.EINTR) {
		continue
	}

	_ = syscall.Kill(-pid, syscall.SIGKILL)

	// Returns once no process holds the console pipe. The process state says how
	// the launcher ended.
	_ = v.command.Wait()

	// A process closes the pipe before its exit is complete.
	if init := v.init.Load(); init != nil {
		awaitExit(init)
	}

	v.finish()
}

// hold opens bubblewrap's only child, the first process of the VM's PID
// namespace. The kernel ends everything in the namespace before that process.
func (v *vm) hold() error {
	if v.init.Load() != nil {
		return nil
	}

	pid := v.command.Process.Pid

	// bubblewrap has one thread, so this lists every child.
	list, err := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/children", pid, pid))
	if err == nil && len(list) == 0 {
		return nil
	}

	child, pidfd := 0, -1
	if err == nil {
		child, err = strconv.Atoi(strings.TrimSpace(string(list)))
	}

	if err == nil {
		pidfd, err = unix.PidfdOpen(child, 0)
	}

	if err != nil {
		return fmt.Errorf("open the VM's process: %w", err)
	}

	// The list was the launcher's only if the launcher still has its number.
	if v.command.Process.Signal(syscall.Signal(0)) == nil {
		v.init.Store(os.NewFile(uintptr(pidfd), "pidfd"))
	} else {
		_ = unix.Close(pidfd)
	}

	return nil
}

// awaitExit kills the process behind a pidfd and returns once it has exited.
func awaitExit(process *os.File) {
	defer func() { _ = process.Close() }()

	//nolint:gosec // A descriptor fits in 32 bits.
	fd := int32(process.Fd())
	_ = unix.PidfdSendSignal(int(fd), unix.SIGKILL, nil, 0)
	poll := []unix.PollFd{{Fd: fd, Events: unix.POLLIN, Revents: 0}}

	for {
		_, err := unix.Poll(poll, -1)
		if !errors.Is(err, unix.EINTR) {
			return
		}
	}
}

// finish removes the VM's sockets and folders and reports the end.
func (v *vm) finish() {
	v.status = v.command.ProcessState.ExitCode()

	wait, ok := v.command.ProcessState.Sys().(syscall.WaitStatus)
	if ok && wait.Signaled() {
		v.status = signalStatus + int(wait.Signal())
	}

	reason := workloads.VMFailed
	if v.destroyed.Load() {
		reason = workloads.VMDestroyed
	}

	// A launcher that exited with 0 stopped by itself, even if Destroy came next.
	if v.status == 0 {
		reason = workloads.VMStopped
	}

	if reason == workloads.VMFailed {
		slog.Error("the hypervisor failed", "status", v.status, "console", string(v.tail()))
	}

	err := v.listener.Close()
	if errors.Is(err, net.ErrClosed) {
		err = nil // Its owner closed it.
	}

	v.cleanup = errors.Join(err, v.console.Close(), v.files.remove())
	v.exited <- workloads.VMExit{Status: v.status, Reason: reason}

	close(v.done)
}

// awaitAPI waits for Cloud Hypervisor's API socket, which shows that every
// layer of the launcher passed.
func (v *vm) awaitAPI(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()

	for {
		_, err := os.Lstat(filepath.Join(v.files.run, apiName))
		if err == nil {
			// Held from now, so that the end of the VM can wait for it.
			return v.hold()
		}

		select {
		case <-v.done:
			return fmt.Errorf("%w: status %d: %q", errStart, v.status, v.tail())
		case <-ctx.Done():
			return fmt.Errorf("%w: %w: %q", errStart, ctx.Err(), v.tail())
		case <-time.After(startPoll):
		}
	}
}

// tail is the end of the console file, for an error.
func (v *vm) tail() []byte {
	data, err := os.ReadFile(filepath.Join(v.files.root, consoleName))
	if err != nil || len(data) == 0 {
		return nil
	}

	return data[max(0, len(data)-tailLimit):]
}
