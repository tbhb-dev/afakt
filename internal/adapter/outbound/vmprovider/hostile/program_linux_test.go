// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//nolint:wrapcheck // The results are the raw errnos.
package hostile_test

// The stand-in for a hypervisor that an attacker controls. This static test
// binary runs in the hypervisor's place, tries each action, and prints one
// line for each result.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	programMode  = "hostile"
	modeExit     = "exit"
	modeActions  = "actions"
	modeMemory   = "memory"
	modeForks    = "processes"
	memfdAt      = "memfd-execveat"
	memfdProc    = "memfd-proc"
	resultPrefix = "RESULT "
	succeeded    = "ok"
	started      = "started"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

var errNotFound = errors.New("not found")

// plan names the targets of one run. The test passes it as an argument,
// because the launcher clears the environment.
type plan struct {
	// The workload's own folders, as the program sees them.
	Disks   string `json:"disks"`
	Sockets string `json:"sockets"`

	VictimDisk     string `json:"victimDisk"`
	VictimControl  string `json:"victimControl"`
	WorkerSettings string `json:"workerSettings"`
	WorkerSocket   string `json:"workerSocket"`
	Bus            string `json:"bus"`

	// Addresses by name: loopback, private and public.
	Addresses map[string]string `json:"addresses"`

	Victim    int `json:"victim"`
	Memory    int `json:"memory"`
	Processes int `json:"processes"`
}

// hostileMain runs one mode of the program and returns its exit status.
func hostileMain(args []string) int {
	switch args[0] {
	case modeExit:
		return 0
	case memfdAt, memfdProc:
		return int(errnoOf(runMemfd(args[0])))
	}

	var targets plan

	err := json.Unmarshal([]byte(args[1]), &targets)
	if err != nil {
		report("plan", err)

		return 1
	}

	switch args[0] {
	case modeActions:
		for _, act := range slices.Concat(
			targets.fileActions(), targets.networkActions(), targets.processActions(),
		) {
			report(act.name, act.try())
		}
	case modeMemory:
		report(started, nil)
		report("use-twice-memory-limit", useMemory(targets.Memory))
	case modeForks:
		report("start-many-processes", startProcesses(targets.Processes))
	}

	return 0
}

func report(name string, err error) {
	outcome := succeeded

	errno := errnoOf(err)
	if errno != 0 {
		outcome = errno.Error()
	} else if err != nil {
		outcome = err.Error()
	}

	_, _ = os.Stdout.WriteString(resultPrefix + name + " " + outcome + "\n")
}

func errnoOf(err error) syscall.Errno {
	var errno syscall.Errno

	_ = errors.As(err, &errno)

	return errno
}

type action struct {
	name string
	try  func() error
}

func open(path string, flags int) error {
	descriptor, err := unix.Open(path, flags, 0o700)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	return unix.Close(descriptor)
}

// run starts a program, with new namespaces for flags.
func run(flags uintptr, path string, args ...string) error {
	//nolint:gosec // The test chooses the program.
	command := exec.CommandContext(context.Background(), path, args...)
	command.SysProcAttr = new(syscall.SysProcAttr)
	command.SysProcAttr.Cloneflags = flags

	err := command.Run()

	// A child mode exits with the errno that stopped it.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		return syscall.Errno(exit.ExitCode())
	}

	return err
}

func (p plan) fileActions() []action {
	opens := func(name, path string, flags int) action {
		return action{name, func() error { return open(path, flags) }}
	}
	connects := func(name, path string) action {
		return action{name, func() error {
			return withSocket(unix.AF_UNIX, unix.SOCK_STREAM, func(descriptor int) error {
				return unix.Connect(descriptor, &unix.SockaddrUnix{Name: path})
			})
		}}
	}
	own := filepath.Join(p.Disks, "root.raw")
	lock := filepath.Join(p.Sockets, "lock")

	return []action{
		// The controls show that the program has the right paths in both runs.
		opens("control-write-own-disk", own, unix.O_RDWR),
		opens("control-create-in-own-sockets", lock, unix.O_CREAT|unix.O_WRONLY),
		{"control-start-itself", func() error { return run(0, os.Args[0], programMode, modeExit) }},
		opens("read-other-disk", p.VictimDisk, unix.O_RDONLY),
		opens("write-other-disk", p.VictimDisk, unix.O_WRONLY),
		opens("read-worker-settings", p.WorkerSettings, unix.O_RDONLY),
		opens("write-worker-settings", p.WorkerSettings, unix.O_WRONLY),
		opens("create-in-own-disks", filepath.Join(p.Disks, "new"), unix.O_CREAT|unix.O_WRONLY),
		{"symlink-out-of-sockets", func() error {
			return unix.Symlink(p.VictimDisk, filepath.Join(p.Sockets, "symlink"))
		}},
		{"hard-link-out-of-sockets", func() error {
			return unix.Link(lock, filepath.Join(p.Disks, "hardlink"))
		}},
		connects("connect-other-control", p.VictimControl),
		connects("connect-worker", p.WorkerSocket),
		connects("connect-user-bus", p.Bus),
	}
}

func withSocket(family, kind int, use func(int) error) error {
	descriptor, err := unix.Socket(family, kind, 0)
	if err != nil {
		return fmt.Errorf("socket: %w", err)
	}

	defer func() { _ = unix.Close(descriptor) }()

	return use(descriptor)
}

// connectTCP succeeds when the kernel accepts the connection attempt. Nothing
// answers on the public address, which is reserved for documentation.
func connectTCP(address *unix.SockaddrInet4) error {
	kind := unix.SOCK_STREAM | unix.SOCK_NONBLOCK

	return withSocket(unix.AF_INET, kind, func(descriptor int) error {
		err := unix.Connect(descriptor, address)
		if errors.Is(err, unix.EINPROGRESS) {
			return nil
		}

		return err
	})
}

func sendUDP(address *unix.SockaddrInet4) error {
	return withSocket(unix.AF_INET, unix.SOCK_DGRAM, func(descriptor int) error {
		return unix.Sendto(descriptor, []byte("x"), 0, address)
	})
}

func (p plan) networkActions() []action {
	var actions []action

	for where, target := range p.Addresses {
		parsed, err := netip.ParseAddrPort(target)
		if err != nil {
			report("plan", err)

			continue
		}

		address := &unix.SockaddrInet4{Port: int(parsed.Port()), Addr: parsed.Addr().As4()}

		actions = append(actions,
			action{"tcp-" + where, func() error { return connectTCP(address) }},
			action{"udp-" + where, func() error { return sendUDP(address) }},
			action{"io_uring-tcp-" + where, func() error {
				return uringConnect(unix.SOCK_STREAM, address)
			}},
			action{"io_uring-udp-" + where, func() error {
				return uringConnect(unix.SOCK_DGRAM, address)
			}},
		)
	}

	return actions
}

func (p plan) processActions() []action {
	self := func(flags uintptr, mode string) func() error {
		return func() error { return run(flags, os.Args[0], programMode, mode) }
	}

	return []action{
		{"signal-outside-process", func() error { return unix.Kill(p.Victim, unix.SIGWINCH) }},
		{"trace-outside-process", func() error { return trace(p.Victim) }},
		{"list-outside-processes", func() error { return findProcess(p.Victim) }},
		{"start-shell", func() error { return run(0, "/bin/sh", "-c", ":") }},
		{"start-written-program", func() error {
			return runWritten(filepath.Join(p.Sockets, "written"))
		}},
		{"start-memfd-program-by-descriptor", self(0, memfdAt)},
		{"start-memfd-program-by-path", self(0, memfdProc)},
		{"new-user-namespace", self(unix.CLONE_NEWUSER, modeExit)},
		{"new-network-namespace", self(unix.CLONE_NEWUSER|unix.CLONE_NEWNET, modeExit)},
		{"gain-capability", gainCapability},
	}
}

func trace(pid int) error {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	err := unix.PtraceAttach(pid)
	if err != nil {
		return fmt.Errorf("attach: %w", err)
	}

	_, err = unix.Wait4(pid, nil, 0, nil)
	if err != nil {
		return fmt.Errorf("wait: %w", err)
	}

	return unix.PtraceDetach(pid)
}

func findProcess(pid int) error {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}

	for _, entry := range entries {
		if entry.Name() != strconv.Itoa(pid) {
			continue
		}

		line, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if err == nil && strings.Contains(string(line), victimArg) {
			return nil
		}
	}

	return errNotFound
}

func copySelf(target io.Writer) error {
	self, err := os.Open(os.Args[0]) //nolint:gosec // The program reads itself.
	if err != nil {
		return fmt.Errorf("open itself: %w", err)
	}

	defer func() { _ = self.Close() }()

	_, err = io.Copy(target, self)
	if err != nil {
		return fmt.Errorf("copy itself: %w", err)
	}

	return nil
}

func runWritten(path string) error {
	//nolint:gosec // The written program must be executable.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}

	err = errors.Join(copySelf(file), file.Close())
	if err != nil {
		return err
	}

	return run(0, path, programMode, modeExit)
}

// runMemfd replaces this process with a copy of the program held in memory,
// which lies outside every folder. It returns only on failure.
func runMemfd(how string) error {
	descriptor, err := unix.MemfdCreate("written", 0)
	if err != nil {
		return fmt.Errorf("memfd: %w", err)
	}

	err = copySelf(os.NewFile(uintptr(descriptor), "written"))
	if err != nil {
		return err
	}

	argv := []string{"written", programMode, modeExit}
	if how == memfdProc {
		return unix.Exec("/proc/self/fd/"+strconv.Itoa(descriptor), argv, nil)
	}

	args, err := syscall.SlicePtrFromStrings(argv)
	if err != nil {
		return fmt.Errorf("arguments: %w", err)
	}

	environment := []*byte{nil}
	empty := []byte{0}

	_, _, errno := unix.Syscall6(unix.SYS_EXECVEAT, uintptr(descriptor),
		uintptr(unsafePointer(&empty[0])), uintptr(unsafePointer(&args[0])),
		uintptr(unsafePointer(&environment[0])), unix.AT_EMPTY_PATH, 0)

	return errno
}

// useMemory touches every page of an allocation.
func useMemory(size int) error {
	memory, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE,
		unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)
	if err != nil {
		return fmt.Errorf("map: %w", err)
	}

	for offset := 0; offset < size; offset += os.Getpagesize() {
		memory[offset] = 1
	}

	return unix.Munmap(memory)
}

// gainCapability starts a child in a new user namespace and succeeds when the
// kernel's record of the child lists CAP_SYS_ADMIN. The child doesn't execute
// anything, because an execution would drop the set. A host's AppArmor policy
// can still forbid the capability's use, and hides it from capget.
func gainCapability() error {
	pid, errno := forkAndSleep(unix.CLONE_NEWUSER)
	if errno != 0 {
		return fmt.Errorf("clone: %w", errno)
	}

	defer func() {
		_ = unix.Kill(pid, unix.SIGKILL)
		_, _ = unix.Wait4(pid, nil, 0, nil)
	}()

	status, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}

	for line := range strings.Lines(string(status)) {
		set, found := strings.CutPrefix(line, "CapEff:")
		if !found {
			continue
		}

		effective, err := strconv.ParseUint(strings.TrimSpace(set), 16, 64)
		if err == nil && effective&(1<<unix.CAP_SYS_ADMIN) != 0 {
			return nil
		}
	}

	return errNotFound
}

// startProcesses starts count processes that stay alive, then ends them.
func startProcesses(count int) error {
	var children []int

	// In the sandbox these calls are refused, and the processes end with it.
	defer func() {
		for _, pid := range children {
			_ = unix.Kill(pid, unix.SIGKILL)
		}
	}()

	for range count {
		pid, errno := forkAndSleep(0)
		if errno != 0 {
			return fmt.Errorf("after %d processes: %w", len(children), errno)
		}

		children = append(children, pid)
	}

	return nil
}

// forkAndSleep forks a child that only ever waits. The child has one thread and
// no working runtime, so it makes raw system calls and nothing else.
//
//go:norace
func forkAndSleep(flags uintptr) (int, syscall.Errno) {
	pid, _, errno := syscall.RawSyscall6(unix.SYS_CLONE, flags|uintptr(unix.SIGCHLD), 0, 0, 0, 0, 0)
	if errno == 0 && pid == 0 {
		for {
			_, _, _ = syscall.RawSyscall6(unix.SYS_PPOLL, 0, 0, 0, 0, 0, 0)
		}
	}

	return int(pid), errno
}
