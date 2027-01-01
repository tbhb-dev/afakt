// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package proxysandbox

// Each try runs in a process of its own, with and without the sandbox. Without it, the try succeeds, so a failure with
// it is the sandbox's.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

const (
	tryVariable     = "PROXYSANDBOX_TRY"
	sandboxVariable = "PROXYSANDBOX_SANDBOX"
	targetVariable  = "PROXYSANDBOX_TARGET"
	done            = "the try got done"
	loopback        = "127.0.0.1:0"
	// The sandboxes that a try can ask for. None is "".
	full, linked, onlyLandlock, oldKernel, noSeccomp = "full", "link", "landlock", "old-kernel", "no-seccomp"
	// The tries that more than one test makes.
	nothingTry, openTry, listenTry, unixTry = "nothing", "open", "listen-tcp", "unix"
	workTry, copyTry, hostNameTry           = "work", "copy", "host name"
	// program starts the built proxy, which its target names.
	program = "the built proxy"
	// everyThread makes the try that its target names, on each thread that was there before the sandbox.
	everyThread = "on every thread"
)

var errNoSandbox = errors.New("no such sandbox")

// The errortype lint asks how the error of a command is compared.
var _ error = (*exec.ExitError)(nil)

func TestMain(m *testing.M) {
	if name := os.Getenv(tryVariable); name != "" {
		os.Exit(child(name, os.Getenv(sandboxVariable), os.Getenv(targetVariable)))
	}

	os.Exit(m.Run())
}

// child applies the sandbox that it's asked for, and then makes one try.
func child(name, sandbox, target string) int {
	if name == program {
		// The built proxy, on a system that refuses a call of its sandbox. It takes this process's place.
		err := refusing(unix.SYS_LANDLOCK_CREATE_RULESET, uint32(unix.ENOSYS))
		if err == nil {
			err = unix.Exec(target, []string{target}, []string{})
		}

		fmt.Println(err)

		return 1
	}

	apply := func() error { return enter(sandbox) }

	var err error

	switch name {
	case everyThread:
		err = everywhere(apply, func() error { return tries()[target]("/dev/null") })
	default:
		err = apply()
		if err == nil {
			err = tries()[name](target)
		}
	}

	if err != nil {
		fmt.Println(err)

		return 1
	}

	fmt.Println(done)

	return 0
}

func enter(sandbox string) error {
	switch sandbox {
	case "":
		return nil
	case full:
		return Apply(false)
	case linked:
		return Apply(true)
	case onlyLandlock:
		return alone()
	case oldKernel:
		return after(unix.SYS_LANDLOCK_CREATE_RULESET, uint32(unix.ENOSYS))
	case noSeccomp:
		return after(unix.SYS_SECCOMP, uint32(unix.EPERM))
	default:
		return fmt.Errorf("%w: %s", errNoSandbox, sandbox)
	}
}

// wrap says which step of a try failed. A nil error stays nil.
func wrap(step string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", step, err)
}

// locked keeps this goroutine on a thread that may gain no privileges, which both layers ask for.
func locked() error {
	runtime.LockOSThread()

	return wrap("set no_new_privs", unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0))
}

// alone applies Landlock without the filter, which would answer first.
func alone() error {
	err := locked()
	if err != nil {
		return err
	}

	return landlock()
}

// after applies the sandbox on a system that fails one call that it needs.
func after(call, with uint32) error {
	err := refusing(call, with)
	if err != nil {
		return err
	}

	return Apply(false)
}

// refusing makes one system call fail, for this process and what it executes.
func refusing(call, with uint32) error {
	err := locked()
	if err != nil {
		return err
	}

	return seccomp([]unix.SockFilter{
		statement(load, offNumber),
		jump(equal, call, 0, 1),
		statement(give, unix.SECCOMP_RET_ERRNO|with),
		statement(give, allow),
	})
}

// everywhere starts threads, applies the sandbox, and then makes the try on each of those threads.
func everywhere(apply, try func() error) error {
	const threads = 8

	var (
		ready, finished sync.WaitGroup
		failed          = make(chan error, threads)
		start           = make(chan struct{})
	)

	for range threads {
		ready.Add(1)
		finished.Go(func() {
			runtime.LockOSThread()
			ready.Done()
			<-start

			failed <- try()
		})
	}

	ready.Wait()

	err := apply()
	if err != nil {
		return err
	}

	close(start)
	finished.Wait()

	for range threads {
		err := <-failed
		if err == nil {
			return nil // One thread got through.
		}

		if !errors.Is(err, os.ErrPermission) {
			return err
		}
	}

	return os.ErrPermission
}

func tries() map[string]func(string) error {
	return map[string]func(string) error{
		nothingTry: func(string) error { return nil },
		openTry: func(path string) error {
			_, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))

			return wrap("read", err)
		},
		"program": start,
		listenTry: listenTCP,
		"listen-udp": func(address string) error {
			_, err := new(net.ListenConfig).ListenPacket(context.Background(), "udp", address)

			return wrap("listen", err)
		},
		unixTry:   func(path string) error { return dial("unix", path) },
		"connect": func(address string) error { return dial("tcp", address) },
		"send":    send,
		"signal": func(pid string) error {
			number, err := strconv.Atoi(pid)
			if err != nil {
				return wrap("read the process's number", err)
			}

			return wrap("signal", unix.Kill(number, 0))
		},
		"code": func(string) error {
			_, err := unix.Mmap(-1, 0, os.Getpagesize(), unix.PROT_READ|unix.PROT_EXEC,
				unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)

			return wrap("map memory", err)
		},
		workTry: work,
		// Landlock has no say in this one, so only the filter refuses it.
		hostNameTry: func(string) error { return wrap("uname", unix.Uname(new(unix.Utsname))) },
		copyTry:     relay,
	}
}

// runnable is the command of a file of this test, which ends by itself.
func runnable(path string, args ...string) *exec.Cmd {
	command := new(exec.Cmd)
	command.Path = path
	command.Args = append([]string{path}, args...)

	return command
}

// start starts a program.
func start(path string) error {
	command := runnable(path, "-test.run=^$")
	command.Env = []string{} // Not a try again.
	// With all three set, Go opens no /dev/null, and gets as far as the new process.
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stderr, os.Stderr

	return wrap("start", command.Run())
}

func listenTCP(address string) error {
	// Landlock knows TCP and not MPTCP, which Go picks for a listener.
	config := new(net.ListenConfig)
	config.SetMultipathTCP(false)

	_, err := config.Listen(context.Background(), "tcp", address)

	return wrap("listen", err)
}

// send sends a datagram from a socket that isn't connected, which anybody could answer.
func send(address string) error {
	parsed, err := netip.ParseAddrPort(address)
	if err != nil {
		return wrap("read the address", err)
	}

	descriptor, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|flags, 0)
	if err != nil {
		return wrap("open a socket", err)
	}

	to := &unix.SockaddrInet4{Port: int(parsed.Port()), Addr: parsed.Addr().As4()}

	return wrap("send", unix.Sendto(descriptor, []byte("x"), 0, to))
}

func dial(network, address string) error {
	conn, err := new(net.Dialer).DialContext(context.Background(), network, address)
	if err != nil {
		return wrap("dial", err)
	}

	return wrap("close", conn.Close())
}

// work is what the proxy's runtime does all the time: new threads, memory, timers, and connections that carry bytes.
func work(address string) error {
	var group sync.WaitGroup

	failed := make(chan error, 32)

	for range cap(failed) {
		group.Go(func() {
			runtime.LockOSThread() // A new thread for some.
			time.Sleep(time.Millisecond)

			conn, err := new(net.Dialer).DialContext(context.Background(), "tcp", address)
			if err != nil {
				failed <- err

				return
			}

			defer func() { _ = conn.Close() }()

			sent := make(chan error, 1)

			go func() {
				_, err := conn.Write(make([]byte, 1<<20))
				if half, ok := conn.(*net.TCPConn); ok && err == nil {
					err = half.CloseWrite()
				}

				sent <- err
			}()

			_, err = io.Copy(io.Discard, conn)
			failed <- errors.Join(err, <-sent)
		})
	}

	group.Wait()
	runtime.GC()

	for range cap(failed) {
		err := <-failed
		if err != nil {
			return wrap("work", err)
		}
	}

	return nil
}

// relay copies from one connection to another, which Go does with splice and a pipe whose size it sets.
func relay(address string) error {
	var conns [2]net.Conn

	for index := range conns {
		conn, err := new(net.Dialer).DialContext(context.Background(), "tcp", address)
		if err != nil {
			return wrap("dial", err)
		}

		defer func() { _ = conn.Close() }()

		conns[index] = conn
	}

	go func() {
		_, _ = conns[0].Write(make([]byte, 1<<20))
		if half, ok := conns[0].(*net.TCPConn); ok {
			_ = half.CloseWrite()
		}
	}()

	// The other end sends back what it gets.
	moved, err := io.Copy(conns[1], conns[0])
	if err == nil && moved != 1<<20 {
		err = io.ErrShortWrite
	}

	return wrap("copy", err)
}

// attempt is one try in a process of its own. It returns what the process said, and whether the filter ended it.
func attempt(t *testing.T, name, sandbox, target string) (string, bool) {
	t.Helper()

	command := runnable(os.Args[0])
	command.Env = []string{
		tryVariable + "=" + name,
		sandboxVariable + "=" + sandbox,
		targetVariable + "=" + target,
	}

	said, err := command.Output()

	if ended, exited := errors.AsType[*exec.ExitError](err); exited {
		status, ok := ended.Sys().(syscall.WaitStatus)
		if ok && status.Signaled() && status.Signal() == syscall.SIGSYS {
			return string(said), true
		}
	}

	return strings.TrimSpace(string(said)), false
}

// shortFolder is a new folder whose path leaves room for a socket's name, which the system limits.
func shortFolder() (string, error) {
	folder, err := os.MkdirTemp("/tmp", "sandbox")

	return folder, wrap("make a short folder", err)
}

// listeners are what the tries reach for, on loopback and in a folder of the test.
func listeners(t *testing.T) (string, string) {
	t.Helper()

	tcp, err := new(net.ListenConfig).Listen(t.Context(), "tcp", loopback)
	if err != nil || tcp == nil {
		t.Fatal(err)

		return "", ""
	}

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	unixSocket, err := new(net.ListenConfig).Listen(t.Context(), "unix", filepath.Join(folder, "s"))
	if err != nil || unixSocket == nil {
		t.Fatal(err)

		return "", ""
	}

	t.Cleanup(func() {
		_ = tcp.Close()
		_ = unixSocket.Close()
		_ = os.RemoveAll(folder)
	})

	for _, listener := range []net.Listener{tcp, unixSocket} {
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}

				go func() {
					_, _ = io.Copy(struct{ io.Writer }{conn}, struct{ io.Reader }{conn})
					_ = conn.Close()
				}()
			}
		}()
	}

	return tcp.Addr().String(), unixSocket.Addr().String()
}

// Safety: the sandbox refuses each of these, and each succeeds without it.
func TestTheSandboxRefuses(t *testing.T) {
	t.Parallel()

	_, socket := listeners(t)
	file := filepath.Join(t.TempDir(), "file")

	err := os.WriteFile(file, []byte("x"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for name, one := range map[string]struct {
		target string
		// refused is what a sandboxed process says. Empty means that the filter ends it.
		refused string
	}{
		openTry:      {file, "permission denied"},
		"program":    {os.Args[0], ""},
		listenTry:    {loopback, ""},
		"listen-udp": {loopback, ""},
		unixTry:      {socket, ""},
		"send":       {"127.0.0.1:9", ""},
		"signal":     {strconv.Itoa(os.Getpid()), ""},
		"code":       {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if said, ended := attempt(t, name, "", one.target); said != done || ended {
				t.Fatalf("without the sandbox: %q, ended %t", said, ended)
			}

			said, ended := attempt(t, name, full, one.target)
			if ended != (one.refused == "") || !strings.Contains(said, one.refused) ||
				strings.Contains(said, done) {
				t.Errorf("with the sandbox: %q, ended %t", said, ended)
			}
		})
	}
}

// Liveness: what the proxy does all the time goes on in the sandbox. With a link, it reaches a Unix socket: any one of
// its user's, which a filter can't narrow to one path.
func TestTheSandboxLetsTheWorkOn(t *testing.T) {
	t.Parallel()

	address, socket := listeners(t)

	for name, one := range map[string]struct{ try, sandbox, target string }{
		nothingTry:       {nothingTry, full, ""},
		workTry:          {workTry, full, address},
		copyTry:          {copyTry, full, address},
		"TCP to any":     {"connect", full, address},
		"the model link": {unixTry, linked, socket},
	} {
		if said, ended := attempt(t, one.try, one.sandbox, one.target); said != done || ended {
			t.Errorf("%s: %q, ended %t", name, said, ended)
		}
	}
}

// Safety: each layer holds every thread that was there before it, and Landlock alone refuses a TCP listener too.
func TestEveryThreadIsHeld(t *testing.T) {
	t.Parallel()

	for _, one := range []struct{ try, sandbox, target string }{
		{everyThread, onlyLandlock, openTry},
		{everyThread, full, hostNameTry},
		{listenTry, onlyLandlock, loopback},
	} {
		said, ended := attempt(t, one.try, one.sandbox, one.target)
		if !strings.Contains(said, "permission denied") || ended {
			t.Errorf("%s %s under %s: %q, ended %t", one.try, one.target, one.sandbox, said, ended)
		}
	}
}

// Safety: a sandbox that can't be applied is an error that says why, and nothing goes on.
func TestASandboxThatCantBeApplied(t *testing.T) {
	t.Parallel()

	for sandbox, why := range map[string]string{
		oldKernel: "the kernel's Landlock is too old",
		noSeccomp: "load the seccomp filter",
	} {
		said, ended := attempt(t, nothingTry, sandbox, "")
		if !strings.Contains(said, why) || strings.Contains(said, done) || ended {
			t.Errorf("%s: %q, ended %t", sandbox, said, ended)
		}
	}
}

// Safety: the built proxy ends with why its sandbox can't be applied, and says nothing to the guest or the supervisor
// before it does. It never says that it's ready, so the supervisor sends it no value and boots no machine.
func TestTheProxyEndsWithoutASandbox(t *testing.T) {
	t.Parallel()

	binary := filepath.Join(
		os.Getenv("TEST_SRCDIR"),
		os.Getenv("TEST_WORKSPACE"),
		os.Getenv("AFAKT_PROXY_TEST_BINARY"),
	)

	sent := handoverToRead(t)

	var said, ready bytes.Buffer

	guest, guestEnd := pair(t)
	supervisor, supervisorEnd := pair(t)
	_, serversEnd := pair(t)

	command := runnable(os.Args[0])
	command.Env = []string{tryVariable + "=" + program, targetVariable + "=" + binary}
	command.Stdin, command.Stderr, command.Stdout = sent, &said, &ready
	command.ExtraFiles = []*os.File{guestEnd, supervisorEnd, serversEnd}

	err := command.Run()
	_ = guestEnd.Close()
	_ = supervisorEnd.Close()

	if err == nil ||
		!strings.Contains(
			said.String(),
			"shut the workload proxy in: the kernel's Landlock is too old",
		) {
		t.Errorf("the proxy said %q and ended with %v", said.String(), err)
	}

	if ready.Len() != 0 {
		t.Errorf("the proxy wrote %q on its standard output", ready.String())
	}

	for name, end := range map[string]*os.File{"guest": guest, "supervisor": supervisor} {
		got, err := io.ReadAll(end)
		if err != nil || len(got) != 0 {
			t.Errorf("the %s got %d bytes and %v", name, len(got), err)
		}
	}
}

// handoverToRead is a document that the proxy takes, with keys that no guest has.
func handoverToRead(t *testing.T) *bytes.Buffer {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	var sent bytes.Buffer

	document := handover.Document{
		WorkloadID:      "wl_1",
		LLMProfile:      "",
		ServerSocket:    "/nowhere/link.sock",
		HostCertificate: []byte("host"),
		HostKey:         handover.NewKey(der),
		AllowPrivate:    nil,
		NameServers:     nil,
		Networks:        []netip.Prefix{netip.MustParsePrefix("127.0.0.1/8")},
		Inherited:       nil,
	}

	err = document.Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	return &sent
}

// pair is the two ends of a stream over a Unix socket.
func pair(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	ends, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}

	near, far := os.NewFile(uintptr(ends[0]), "near"), os.NewFile(uintptr(ends[1]), "far")

	t.Cleanup(func() {
		_ = near.Close()
		_ = far.Close()
	})

	return near, far
}
