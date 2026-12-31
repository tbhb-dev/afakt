// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package proxysandbox

import "golang.org/x/sys/unix"

// The filter's answers.
const (
	allow = uint32(unix.SECCOMP_RET_ALLOW)
	kill  = uint32(unix.SECCOMP_RET_KILL_PROCESS)
	// refuse fails the call without running it, for the few that Go makes and can do without.
	refuse = unix.SECCOMP_RET_ERRNO | uint32(unix.EACCES)
	// unknown makes a C library fall back from clone3 to clone.
	unknown = unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)
)

// Offsets into struct seccomp_data: the number, the architecture, and the low half of each of three arguments.
const (
	offNumber = 0
	offArch   = 4
	arg0      = 16
	arg1      = 24
	arg2      = 32
)

const (
	load   = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
	equal  = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
	hasBit = unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K
	give   = unix.BPF_RET | unix.BPF_K
)

// The flags that Go's net gives each socket.
const flags = unix.SOCK_CLOEXEC | unix.SOCK_NONBLOCK

// A rule decides one system call. Every path of its body ends in an answer.
type rule struct {
	number uintptr
	body   []unix.SockFilter
}

func statement(code uint16, k uint32) unix.SockFilter {
	return unix.SockFilter{Code: code, Jt: 0, Jf: 0, K: k}
}

func jump(code uint16, k uint32, ifTrue, ifFalse uint8) unix.SockFilter {
	return unix.SockFilter{Code: code, Jt: ifTrue, Jf: ifFalse, K: k}
}

func answer(number uintptr, with uint32) rule {
	return rule{number, []unix.SockFilter{statement(give, with)}}
}

// oneOf allows the call when the argument at off has one of the values.
func oneOf(number uintptr, off uint32, values ...uint32) rule {
	body := []unix.SockFilter{statement(load, off)}
	for _, value := range values {
		body = append(body, jump(equal, value, 0, 1), statement(give, allow))
	}

	return rule{number, append(body, statement(give, kill))}
}

// noExec allows mmap and mprotect without memory that can run.
func noExec(number uintptr) rule {
	return rule{number, []unix.SockFilter{
		statement(load, arg2),
		jump(hasBit, unix.PROT_EXEC, 0, 1),
		statement(give, kill),
		statement(give, allow),
	}}
}

// family is what socket(2) may make of one address family: these types, with the protocol 0.
func family(domain uint32, types ...uint32) []unix.SockFilter {
	const rest = 6 // The instructions around the types.

	count := uint8(len(types)) //nolint:gosec // There are two types at most.
	body := []unix.SockFilter{jump(equal, domain, 0, count+rest), statement(load, arg1)}

	for index, kind := range types {
		toProtocol := count - uint8(index) //nolint:gosec // The index is below the count.
		body = append(body, jump(equal, kind|flags, toProtocol, 0))
	}

	return append(body,
		statement(give, kill),
		statement(load, arg2),
		jump(equal, 0, 0, 1),
		statement(give, allow),
		statement(give, kill),
	)
}

func socket(link bool) rule {
	body := []unix.SockFilter{statement(load, arg0)}
	body = append(body, family(unix.AF_INET, unix.SOCK_STREAM, unix.SOCK_DGRAM)...)
	body = append(body, family(unix.AF_INET6, unix.SOCK_STREAM, unix.SOCK_DGRAM)...)

	if link {
		// The model link is a Unix socket of the server, and a filter can't read the path that a socket connects
		// to: until that link goes away, a proxy that was taken over can connect to any Unix socket of its user.
		body = append(body, family(unix.AF_UNIX, unix.SOCK_STREAM)...)
	}

	return rule{unix.SYS_SOCKET, append(body, statement(give, kill))}
}

// setOption allows every option of SOL_SOCKET and IPPROTO_TCP, and IPV6_V6ONLY alone of the others.
func setOption() rule {
	// How many instructions each jump passes: two levels to the one that allows, and another level to the last.
	const fromSocket, fromTCP, toLast = 4, 3, 3

	return rule{unix.SYS_SETSOCKOPT, []unix.SockFilter{
		statement(load, arg1),
		jump(equal, unix.SOL_SOCKET, fromSocket, 0),
		jump(equal, unix.IPPROTO_TCP, fromTCP, 0),
		jump(equal, unix.IPPROTO_IPV6, 0, toLast),
		statement(load, arg2),
		jump(equal, unix.IPV6_V6ONLY, 0, 1),
		statement(give, allow),
		statement(give, kill),
	}}
}

// The calls that are allowed with any arguments.
func plain() []uintptr {
	return append(
		archCalls(),
		// Data.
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
		// Waiting.
		unix.SYS_EPOLL_CREATE1,
		unix.SYS_EPOLL_CTL,
		unix.SYS_EPOLL_PWAIT,
		unix.SYS_FUTEX,
		unix.SYS_NANOSLEEP,
		unix.SYS_CLOCK_NANOSLEEP,
		unix.SYS_RESTART_SYSCALL,
		// Time.
		unix.SYS_CLOCK_GETTIME,
		unix.SYS_TIMER_CREATE,
		unix.SYS_TIMER_SETTIME,
		unix.SYS_TIMER_DELETE,
		unix.SYS_SETITIMER,
		// Go's runtime.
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
		// Socket details.
		unix.SYS_GETSOCKOPT,
		unix.SYS_GETSOCKNAME,
		unix.SYS_GETPEERNAME,
		// The network. No sendto or sendmsg: Go's net uses read and write, and either call would give a UDP socket
		// that anybody can send to.
		unix.SYS_CONNECT,
	)
}

// rules is the allow list. pid is the process that installs it.
func rules(pid int, link bool) []rule {
	allowed := plain()
	list := make([]rule, 0, len(allowed))

	for _, number := range allowed {
		list = append(list, answer(number, allow))
	}

	return append(list,
		// Go's resolver looks at /etc/hosts, /etc/resolv.conf, /etc/nsswitch.conf and the host's name before it
		// asks a name server, again and again. It goes on without them.
		answer(unix.SYS_OPENAT, refuse),
		answer(sysStatAt, refuse),
		answer(unix.SYS_UNAME, refuse),

		noExec(unix.SYS_MMAP),
		noExec(unix.SYS_MPROTECT),
		// A thread, never a process.
		rule{unix.SYS_CLONE, []unix.SockFilter{
			statement(load, arg0),
			jump(hasBit, unix.CLONE_THREAD, 0, 1),
			statement(give, allow),
			statement(give, kill),
		}},
		answer(unix.SYS_CLONE3, unknown),
		oneOf(unix.SYS_TGKILL, arg0, uint32(pid)), //nolint:gosec // A process ID fits in 32 bits.
		socket(link),
		// F_SETPIPE_SZ is for Go's copy from one connection to another, which goes through a pipe.
		oneOf(
			unix.SYS_FCNTL,
			arg1,
			unix.F_GETFL,
			unix.F_SETFL,
			unix.F_GETFD,
			unix.F_SETFD,
			unix.F_DUPFD_CLOEXEC,
			unix.F_SETPIPE_SZ,
		),
		setOption(),
		oneOf(unix.SYS_PRCTL, arg0, unix.PR_SET_VMA),
	)
}

// filter turns the rules into a program that ends the process on every other call, and on a call of another
// architecture.
func filter(pid int, link bool) []unix.SockFilter {
	program := []unix.SockFilter{
		statement(load, offArch),
		jump(equal, arch, 1, 0),
		statement(give, kill),
		statement(load, offNumber),
	}
	program = append(program, secondTable()...)

	for _, one := range rules(pid, link) {
		//nolint:gosec // A call's number fits in 32 bits, and a body has a few dozen instructions.
		program = append(program, jump(equal, uint32(one.number), 0, uint8(len(one.body))))
		program = append(program, one.body...)
	}

	return append(program, statement(give, kill))
}
