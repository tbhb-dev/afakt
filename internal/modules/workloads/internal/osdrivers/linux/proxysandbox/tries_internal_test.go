// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package proxysandbox

// Each try runs in a process of its own, with and without the sandbox. Without it, the try succeeds, so a failure with
// it is the sandbox's.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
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
)

const (
	tryVariable    = "PROXYSANDBOX_TRY"
	sandboxVariable = "PROXYSANDBOX_SANDBOX"
	targetVariable = "PROXYSANDBOX_TARGET"
	done           = "the try got done"
)

func TestMain(m *testing.M) {
	if name := os.Getenv(tryVariable); name != "" {
		os.Exit(child(name, os.Getenv(sandboxVariable), os.Getenv(targetVariable)))
	}

	os.Exit(m.Run())
}

// child applies the sandbox that it's asked for, and then makes one try.
func child(name, sandbox, target string) int {
	err := enter(sandbox)
	if err == nil {
		err = tries()[name](target)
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
	case "full":
		return Apply(false)
	case "link":
		return Apply(true)
	case "landlock":
		return alone()
	case "old-kernel":
		return after(unix.SYS_LANDLOCK_CREATE_RULESET, unix.ENOSYS)
	case "no-seccomp":
		return after(unix.SYS_SECCOMP, unix.EPERM)
	default:
		return fmt.Errorf("no sandbox %q", sandbox)
	}
}

// alone applies Landlock without the filter, which would answer first.
func alone() error {
	runtime.LockOSThread()

	err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err != nil {
		return err
	}

	return landlock()
}

// after applies the sandbox on a system that fails one call that it needs.
func after(call uint32, with syscall.Errno) error {
	runtime.LockOSThread()

	err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err != nil {
		return err
	}

	err = seccomp([]unix.SockFilter{
		statement(load, offNumber),
		jump(equal, call, 0, 1),
		statement(give, unix.SECCOMP_RET_ERRNO|uint32(with)),
		statement(give, allow),
	})
	if err != nil {
		return err
	}

	return Apply(false)
}

// onOtherThreads makes the try on several threads that were there before.
func everywhere(try func() error) error {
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
	close(start)
	finished.Wait()

	for range threads {
		if err := <-failed; err == nil {
			return nil // One thread got through.
		} else if !errors.Is(err, os.ErrPermission) {
			return err
		}
	}

	return os.ErrPermission
}

func tries() map[string]func(string) error {
	return map[string]func(string) error{
		"nothing": func(string) error { return nil },
		"open":    func(path string) error { _, err := os.ReadFile(path); return err },
		"program": func(path string) error {
			command := exec.Command(path, "-test.run=^$")
			command.Env = []string{} // Not a try again.
			// With all three set, Go opens no /dev/null, and gets as far as the new process.
			command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stderr, os.Stderr

			return command.Run()
		},
		"listen-tcp": func(address string) error {
			// Landlock knows TCP and not MPTCP, which Go picks for a listener.
			config := new(net.ListenConfig)
			config.SetMultipathTCP(false)

			_, err := config.Listen(context.Background(), "tcp", address)

			return err
		},
		"listen-udp": func(address string) error {
			_, err := new(net.ListenConfig).ListenPacket(context.Background(), "udp", address)

			return err
		},
		"unix":    func(path string) error { return dial("unix", path) },
		"connect": func(address string) error { return dial("tcp", address) },
		"send": func(address string) error {
			to := netAddress(address)

			descriptor, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, 0)
			if err != nil {
				return err
			}

			return unix.Sendto(descriptor, []byte("x"), 0, to)
		},
		"signal": func(pid string) error {
			number, err := strconv.Atoi(pid)
			if err != nil {
				return err
			}

			return unix.Kill(number, 0)
		},
		"code": func(string) error {
			_, err := unix.Mmap(-1, 0, os.Getpagesize(), unix.PROT_READ|unix.PROT_EXEC,
				unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)

			return err
		},
		"open-everywhere": func(path string) error {
			return everywhere(func() error { _, err := os.ReadFile(path); return err })
		},
		"work": work,
	}
}

func netAddress(address string) *unix.SockaddrInet4 {
	parsed, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return new(unix.SockaddrInet4)
	}

	to := &unix.SockaddrInet4{Port: parsed.Port, Addr: [4]byte{}}
	copy(to.Addr[:], parsed.IP.To4())

	return to
}

func dial(network, address string) error {
	conn, err := new(net.Dialer).DialContext(context.Background(), network, address)
	if err != nil {
		return err
	}

	return conn.Close()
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

			_, err = conn.Write(make([]byte, 1<<20))
			if err == nil {
				half, _ := conn.(*net.TCPConn)
				err = half.CloseWrite()
			}

			if err == nil {
				_, err = io.Copy(io.Discard, conn)
			}

			failed <- err
		})
	}

	group.Wait()
	runtime.GC()

	for range cap(failed) {
		if err := <-failed; err != nil {
			return err
		}
	}

	return nil
}

// attempt is one try in a process of its own. It returns what the process said, and whether the filter ended it.
func attempt(t *testing.T, name, sandbox, target string) (string, bool) {
	t.Helper()

	command := exec.CommandContext(t.Context(), os.Args[0])
	command.Env = []string{tryVariable + "=" + name, sandboxVariable + "=" + sandbox, targetVariable + "=" + target}

	said, err := command.Output()

	var ended *exec.ExitError
	if errors.As(err, &ended) {
		status, ok := ended.Sys().(syscall.WaitStatus)
		if ok && status.Signaled() && status.Signal() == syscall.SIGSYS {
			return string(said), true
		}
	}

	return strings.TrimSpace(string(said)), false
}

// listeners are what the tries reach for, on loopback and in a folder of the test.
func listeners(t *testing.T) (string, string) {
	t.Helper()

	tcp, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || tcp == nil {
		t.Fatal(err)

		return "", ""
	}

	folder, err := os.MkdirTemp("/tmp", "sandbox") // A socket's path is short.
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
					_, _ = io.Copy(io.Discard, conn)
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
		"open":       {file, "permission denied"},
		"program":    {os.Args[0], ""},
		"listen-tcp": {"127.0.0.1:0", ""},
		"listen-udp": {"127.0.0.1:0", ""},
		"unix":       {socket, ""},
		"send":       {"127.0.0.1:9", ""},
		"signal":     {strconv.Itoa(os.Getpid()), ""},
		"code":       {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if said, ended := attempt(t, name, "", one.target); said != done || ended {
				t.Fatalf("without the sandbox: %q, ended %t", said, ended)
			}

			said, ended := attempt(t, name, "full", one.target)
			if ended != (one.refused == "") || !strings.Contains(said, one.refused) || strings.Contains(said, done) {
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
		"nothing":        {"nothing", "full", ""},
		"work":           {"work", "full", address},
		"TCP to any":     {"connect", "full", address},
		"the model link": {"unix", "link", socket},
	} {
		if said, ended := attempt(t, one.try, one.sandbox, one.target); said != done || ended {
			t.Errorf("%s: %q, ended %t", name, said, ended)
		}
	}
}

// Safety: Landlock alone, on every thread, refuses a file and a TCP listener.
func TestLandlockHoldsEveryThread(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "file")

	err := os.WriteFile(file, []byte("x"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for name, target := range map[string]string{"open-everywhere": file, "listen-tcp": "127.0.0.1:0"} {
		said, ended := attempt(t, name, "landlock", target)
		if !strings.Contains(said, "permission denied") || ended {
			t.Errorf("%s: %q, ended %t", name, said, ended)
		}
	}
}

// Safety: a sandbox that can't be applied is an error that says why, and nothing goes on.
func TestASandboxThatCantBeApplied(t *testing.T) {
	t.Parallel()

	for sandbox, why := range map[string]string{
		"old-kernel": "the kernel's Landlock is too old",
		"no-seccomp": "load the seccomp filter",
	} {
		said, ended := attempt(t, "nothing", sandbox, "")
		if !strings.Contains(said, why) || strings.Contains(said, done) || ended {
			t.Errorf("%s: %q, ended %t", sandbox, said, ended)
		}
	}
}
