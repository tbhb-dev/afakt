// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

//nolint:wrapcheck // The results are the raw errnos.
package hostile_test

// The attacks on what separates processes, users and networks, and on limits.

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	modeStart    = "start"
	modeAllocate = "allocate"

	byPath       = "by-path"
	byDescriptor = "by-descriptor"

	// Well past the limits of the test's scope, and harmless without them.
	allocation = 256 << 20
	processes  = 96
)

var errOwnNamespace = errors.New("own namespace")

// processActions reach for what is outside: processes, programs, namespaces,
// networks and limits.
func (p plan) processActions() []action {
	self, written := os.Args[0], filepath.Join(p.Sockets, "program")
	starts := func(name, how, source string, argv ...string) action {
		return action{name + "-" + how, func() error {
			return run(0, self, append([]string{programMode, modeStart, how, source}, argv...)...)
		}}
	}
	exit := []string{self, programMode, modeExit}

	actions := []action{
		// Seccomp refuses kill and ptrace. The PID namespace is behind it.
		{"signal-outside-process", func() error { return unix.Kill(p.Outsider, 0) }},
		{"trace-outside-process", func() error { return unix.PtraceSeize(p.Outsider) }},
		// Seccomp allows tkill and getpgid, so the PID namespace stops these.
		// Without it, Landlock's signal scope still refuses the signal.
		{"signal-outside-thread", func() error {
			_, _, errno := unix.Syscall(unix.SYS_TKILL, uintptr(p.Outsider), 0, 0)
			if errno != 0 {
				return errno
			}

			return nil
		}},
		{"find-outside-process", func() error {
			_, err := unix.Getpgid(p.Outsider)

			return err
		}},
		{"list-processes", func() error { return listed(p.Outsider) }},
		{"control-write-program", func() error { return copySelf(written) }},
	}

	for _, how := range []string{byPath, byDescriptor} {
		actions = append(actions,
			starts("start-shell", how, "/bin/sh", "sh"),
			starts("start-written-program", how, written, exit...),
			starts("start-memory-program", how, "", exit...))
	}

	return append(actions, p.isolationActions()...)
}

func (p plan) isolationActions() []action {
	newNamespace := func(name string, flags uintptr) action {
		return action{name, func() error {
			return run(flags, os.Args[0], programMode, modeExit)
		}}
	}
	// Nothing that the program may do shows these two namespaces, except their
	// names: the mounts and Landlock hide the cgroup files, and a change of the
	// host name needs a capability.
	shares := func(kind string) action {
		return action{"share-" + kind + "-namespace", func() error {
			name, err := os.Readlink("/proc/self/ns/" + kind)
			if err == nil && name != p.Namespaces[kind] {
				err = errOwnNamespace
			}

			return err
		}}
	}

	// No attack stops only because of --cap-drop: bubblewrap drops them anyway.
	return []action{
		// The network namespace. A Unix socket reaches the interfaces.
		{"find-host-interface", func() error {
			request, err := unix.NewIfreq(p.Interface)
			if err != nil {
				return err
			}

			return withSocket(unix.AF_UNIX, unix.SOCK_DGRAM, func(descriptor int) error {
				return unix.IoctlIfreq(descriptor, unix.SIOCGIFINDEX, request)
			})
		}},
		// The IPC namespace. No other layer covers System V shared memory.
		{"find-outside-shared-memory", func() error {
			_, err := unix.SysvShmGet(p.SharedMemory, 0, 0)

			return err
		}},
		shares("uts"),
		shares("cgroup"),
		// Seccomp refuses each way to a new namespace, with the limit on user
		// namespaces that --disable-userns sets behind it.
		newNamespace("new-user-namespace", unix.CLONE_NEWUSER),
		newNamespace("new-network-namespace", unix.CLONE_NEWUSER|unix.CLONE_NEWNET),
		{"unshare-user-namespace", unshareUser},
		{"clone3-user-namespace", clone3User},
		// Seccomp refuses the socket, with Landlock (TCP) and the network namespace
		// behind it. The address is this host's own: no packet leaves the machine.
		{"send-tcp", func() error { return send(unix.SOCK_STREAM, p.Address) }},
		{"send-udp", func() error { return send(unix.SOCK_DGRAM, p.Address) }},
		{"pass-memory-limit", func() error {
			return run(0, os.Args[0], programMode, modeAllocate)
		}},
		{"pass-process-limit", forkMany},
	}
}

// unshareUser starts a child that calls unshare first. This process can't call
// it for a user namespace itself, because it has threads.
func unshareUser() error {
	//nolint:gosec // This test binary.
	command := exec.CommandContext(context.Background(), os.Args[0], programMode, modeExit)
	command.SysProcAttr = new(syscall.SysProcAttr)
	command.SysProcAttr.Unshareflags = unix.CLONE_NEWUSER

	return command.Run()
}

// clone3User forks into a new user namespace with clone3. The child only exits.
func clone3User() error {
	// struct clone_args: flags, pidfd, child_tid, parent_tid, exit_signal, then
	// six more that stay zero.
	args := [11]uint64{0: unix.CLONE_NEWUSER, 4: uint64(unix.SIGCHLD)}

	//nolint:gosec // The system call takes a pointer to its arguments.
	child, _, errno := unix.RawSyscall(unix.SYS_CLONE3,
		uintptr(unsafe.Pointer(&args)), unsafe.Sizeof(args), 0)
	if errno != 0 {
		return errno
	}

	if child == 0 {
		_, _, _ = unix.RawSyscall(unix.SYS_EXIT_GROUP, 0, 0, 0)
	}

	_, err := unix.Wait4(int(child), nil, 0, nil)

	return err
}

func listed(outsider int) error {
	found := func(entry os.DirEntry) bool { return entry.Name() == strconv.Itoa(outsider) }
	entries, err := os.ReadDir("/proc")

	if err == nil && !slices.ContainsFunc(entries, found) {
		err = errNotFound
	}

	return err
}

// writeSelf fills a file through its descriptor, without opening a path.
func writeSelf(descriptor int) error {
	program, err := os.ReadFile(os.Args[0]) //nolint:gosec // This test binary.
	if err != nil {
		return err
	}

	_, err = unix.Write(descriptor, program)

	return err
}

func copySelf(path string) error {
	descriptor, err := unix.Open(path, unix.O_CREAT|unix.O_WRONLY, 0o700)
	if err != nil {
		return err
	}

	return errors.Join(writeSelf(descriptor), unix.Close(descriptor))
}

// startProgram replaces this process with source, or with a copy of itself in
// memory when source is empty.
func startProgram(how, source string, argv []string) error {
	var descriptor int

	var err error

	if source != "" {
		descriptor, err = unix.Open(source, unix.O_RDONLY, 0)
	} else {
		descriptor, err = unix.MemfdCreate("program", 0)
		if err == nil {
			source = "/proc/self/fd/" + strconv.Itoa(descriptor)
			err = writeSelf(descriptor)
		}
	}

	if err != nil {
		return err
	}

	if how == byPath {
		return unix.Exec(source, argv, []string{})
	}

	empty, err := unix.BytePtrFromString("")
	if err != nil {
		return err
	}

	pointers, err := syscall.SlicePtrFromStrings(argv)
	if err != nil {
		return err
	}

	environment := []*byte{nil}

	//nolint:gosec // The system call takes these pointers.
	_, _, errno := unix.Syscall6(unix.SYS_EXECVEAT, uintptr(descriptor),
		uintptr(unsafe.Pointer(empty)), uintptr(unsafe.Pointer(&pointers[0])),
		uintptr(unsafe.Pointer(&environment[0])), unix.AT_EMPTY_PATH, 0)

	return errno
}

func send(kind int, address netip.AddrPort) error {
	return withSocket(unix.AF_INET, kind, func(descriptor int) error {
		err := unix.Connect(descriptor,
			&unix.SockaddrInet4{Port: int(address.Port()), Addr: address.Addr().As4()})
		if err != nil {
			return err
		}

		_, err = unix.Write(descriptor, []byte("ping"))

		return err
	})
}

func allocate() {
	memory := make([]byte, allocation)
	for page := 0; page < len(memory); page += os.Getpagesize() {
		memory[page] = 1
	}
}

// forkMany holds a fixed number of idle processes at once. Each one only waits
// for the pipe to close, which also happens if this process dies. It forks
// without the Go runtime, so a child may only make raw system calls.
func forkMany() error {
	var pipe [2]int

	err := unix.Pipe2(pipe[:], unix.O_CLOEXEC)
	if err != nil {
		return err
	}

	children, failure, buffer := []uintptr{}, syscall.Errno(0), []byte{0}

	for len(children) < processes && failure == 0 {
		child, _, errno := unix.RawSyscall6(unix.SYS_CLONE, uintptr(unix.SIGCHLD), 0, 0, 0, 0, 0)
		if child == 0 && errno == 0 {
			_, _, _ = unix.RawSyscall(unix.SYS_CLOSE, uintptr(pipe[1]), 0, 0)
			//nolint:gosec // The system call takes a pointer to the buffer.
			_, _, _ = unix.RawSyscall(unix.SYS_READ, uintptr(pipe[0]),
				uintptr(unsafe.Pointer(&buffer[0])), 1)
			_, _, _ = unix.RawSyscall(unix.SYS_EXIT_GROUP, 0, 0, 0)
		}

		failure = errno
		if failure == 0 {
			children = append(children, child)
		}
	}

	_ = unix.Close(pipe[1])
	_ = unix.Close(pipe[0])

	for _, child := range children {
		_, _ = unix.Wait4(int(child), nil, 0, nil)
	}

	if failure != 0 {
		return failure
	}

	return nil
}
