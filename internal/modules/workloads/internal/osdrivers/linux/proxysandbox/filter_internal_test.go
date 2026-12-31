// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package proxysandbox

import (
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

const ownPID = 4321

// run is what the kernel does with a filter's program: the answer for one call.
func run(t *testing.T, program []unix.SockFilter, call [5]uint32) uint32 {
	t.Helper()

	words := map[uint32]uint32{
		offNumber: call[0],
		offArch:   call[1],
		arg0:      call[2],
		arg1:      call[3],
		arg2:      call[4],
	}

	var value uint32

	for next := 0; next < len(program); next++ {
		one := program[next]
		matches := false

		switch one.Code {
		case load:
			value = words[one.K]

			continue
		case give:
			return one.K
		case equal:
			matches = value == one.K
		case hasBit:
			matches = value&one.K != 0
		case unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K:
			matches = value >= one.K
		default:
			t.Fatalf("an instruction that the test doesn't know: %#x", one.Code)
		}

		if matches {
			next += int(one.Jt)
		} else {
			next += int(one.Jf)
		}
	}

	t.Fatal("the program ends without an answer")

	return 0
}

func ask(t *testing.T, link bool, number uintptr, args ...uint32) uint32 {
	t.Helper()

	//nolint:gosec // A system call's number fits in 32 bits.
	call := [5]uint32{uint32(number), arch, 0, 0, 0}
	copy(call[2:], args)

	return run(t, filter(ownPID, link), call)
}

// listedCalls are the calls that go on with any arguments, written out here apart from the code that they check.
func listedCalls() []uintptr {
	return append(
		archCalls(),
		unix.SYS_READ,
		unix.SYS_WRITE,
		unix.SYS_CLOSE,
		unix.SYS_FSTAT,
		unix.SYS_SPLICE,
		unix.SYS_RECVMSG,
		unix.SYS_RECVFROM,
		unix.SYS_SHUTDOWN,
		unix.SYS_DUP,
		unix.SYS_DUP3,
		unix.SYS_PIPE2,
		unix.SYS_EVENTFD2,
		unix.SYS_GETRANDOM,
		unix.SYS_EPOLL_CREATE1,
		unix.SYS_EPOLL_CTL,
		unix.SYS_EPOLL_PWAIT,
		unix.SYS_FUTEX,
		unix.SYS_NANOSLEEP,
		unix.SYS_CLOCK_NANOSLEEP,
		unix.SYS_RESTART_SYSCALL,
		unix.SYS_CLOCK_GETTIME,
		unix.SYS_TIMER_CREATE,
		unix.SYS_TIMER_SETTIME,
		unix.SYS_TIMER_DELETE,
		unix.SYS_SETITIMER,
		unix.SYS_SCHED_YIELD,
		unix.SYS_SCHED_GETAFFINITY,
		unix.SYS_GETPID,
		unix.SYS_GETPPID,
		unix.SYS_GETTID,
		unix.SYS_RT_SIGACTION,
		unix.SYS_RT_SIGPROCMASK,
		unix.SYS_RT_SIGRETURN,
		unix.SYS_SIGALTSTACK,
		unix.SYS_MUNMAP,
		unix.SYS_MADVISE,
		unix.SYS_EXIT,
		unix.SYS_EXIT_GROUP,
		unix.SYS_GETSOCKOPT,
		unix.SYS_GETSOCKNAME,
		unix.SYS_GETPEERNAME,
		unix.SYS_CONNECT,
		// With no memory that can run, these go on without arguments too.
		unix.SYS_MMAP,
		unix.SYS_MPROTECT,
	)
}

// Safety: every call that isn't in this list ends the process, whatever its number.
func TestOnlyListedCallsGoOn(t *testing.T) {
	t.Parallel()

	listed := listedCalls()

	for number := range uintptr(1024) {
		want := kill

		switch {
		case slices.Contains(listed, number):
			want = allow
		case number == unix.SYS_OPENAT || number == sysStatAt || number == unix.SYS_UNAME:
			want = refuse
		case number == unix.SYS_CLONE3:
			want = unknown
		case number == unix.SYS_CLONE:
			// With no argument it has no CLONE_THREAD, so it would make a process.
			if got := ask(t, true, number); got != kill {
				t.Errorf("clone of a process: got %#x", got)
			}

			continue
		}

		if got := ask(t, true, number); got != want {
			t.Errorf("call %d: got %#x, want %#x", number, got, want)
		}
	}
}

// Safety: the arguments that would give the process more than it needs end it.
func TestArguments(t *testing.T) {
	t.Parallel()

	const (
		stream = unix.SOCK_STREAM | flags
		packet = unix.SOCK_DGRAM | flags
	)

	for name, call := range map[string]struct {
		link   bool
		number uintptr
		args   []uint32
		want   uint32
	}{
		"TCP":                      {false, unix.SYS_SOCKET, []uint32{unix.AF_INET, stream, 0}, allow},
		"UDP over IPv6":            {false, unix.SYS_SOCKET, []uint32{unix.AF_INET6, packet, 0}, allow},
		"a raw socket":             {false, unix.SYS_SOCKET, []uint32{unix.AF_INET, unix.SOCK_RAW | flags, 0}, kill},
		"a protocol":               {false, unix.SYS_SOCKET, []uint32{unix.AF_INET, stream, unix.IPPROTO_MPTCP}, kill},
		"a blocking socket":        {false, unix.SYS_SOCKET, []uint32{unix.AF_INET, unix.SOCK_STREAM, 0}, kill},
		"netlink":                  {true, unix.SYS_SOCKET, []uint32{unix.AF_NETLINK, packet, 0}, kill},
		"a Unix socket, no link":   {false, unix.SYS_SOCKET, []uint32{unix.AF_UNIX, stream, 0}, kill},
		"the link's socket":        {true, unix.SYS_SOCKET, []uint32{unix.AF_UNIX, stream, 0}, allow},
		"a Unix datagram":          {true, unix.SYS_SOCKET, []uint32{unix.AF_UNIX, packet, 0}, kill},
		"memory that can run":      {false, unix.SYS_MMAP, []uint32{0, 0, unix.PROT_EXEC}, kill},
		"memory that becomes code": {false, unix.SYS_MPROTECT, []uint32{0, 0, unix.PROT_EXEC}, kill},
		"a thread":                 {false, unix.SYS_CLONE, []uint32{unix.CLONE_THREAD}, allow},
		"a signal to itself":       {false, unix.SYS_TGKILL, []uint32{ownPID}, allow},
		"a signal to another":      {false, unix.SYS_TGKILL, []uint32{1}, kill},
		"a descriptor's flags":     {false, unix.SYS_FCNTL, []uint32{3, unix.F_SETFL}, allow},
		"a pipe's size":            {false, unix.SYS_FCNTL, []uint32{3, unix.F_SETPIPE_SZ}, allow},
		"a descriptor's owner":     {false, unix.SYS_FCNTL, []uint32{3, unix.F_SETOWN}, kill},
		"a socket option":          {false, unix.SYS_SETSOCKOPT, []uint32{3, unix.SOL_SOCKET, unix.SO_KEEPALIVE}, allow},
		"a TCP option":             {false, unix.SYS_SETSOCKOPT, []uint32{3, unix.IPPROTO_TCP, unix.TCP_NODELAY}, allow},
		"IPv6 only":                {false, unix.SYS_SETSOCKOPT, []uint32{3, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY}, allow},
		"another IPv6 option":      {false, unix.SYS_SETSOCKOPT, []uint32{3, unix.IPPROTO_IPV6, unix.IPV6_HDRINCL}, kill},
		"an IP option":             {false, unix.SYS_SETSOCKOPT, []uint32{3, unix.IPPROTO_IP, unix.IP_HDRINCL}, kill},
		"a name for memory":        {false, unix.SYS_PRCTL, []uint32{unix.PR_SET_VMA}, allow},
		"another prctl":            {false, unix.SYS_PRCTL, []uint32{unix.PR_SET_DUMPABLE}, kill},
	} {
		if got := ask(t, call.link, call.number, call.args...); got != call.want {
			t.Errorf("%s: got %#x, want %#x", name, got, call.want)
		}
	}
}

// Safety: a call of another architecture ends the process.
func TestAnotherArchitecture(t *testing.T) {
	t.Parallel()

	other := uint32(unix.AUDIT_ARCH_I386)

	if got := run(
		t,
		filter(ownPID, true),
		[5]uint32{uint32(unix.SYS_READ), other, 0, 0, 0},
	); got != kill {
		t.Errorf("got %#x", got)
	}
}
