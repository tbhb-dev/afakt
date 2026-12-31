// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

package proxysandbox

// Each try runs in a process of its own, with and without the sandbox. Without it, the try succeeds, so a failure with
// it is the sandbox's. No test listens on a network address of the Mac: its firewall would ask a person.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	tryVariable     = "PROXYSANDBOX_TRY"
	sandboxVariable = "PROXYSANDBOX_SANDBOX"
	targetVariable  = "PROXYSANDBOX_TARGET"
	linkVariable    = "PROXYSANDBOX_LINK"
	done            = "the try got done"
	refused         = "operation not permitted"
)

func TestMain(m *testing.M) {
	if name := os.Getenv(tryVariable); name != "" {
		os.Exit(
			child(
				name,
				os.Getenv(sandboxVariable),
				os.Getenv(linkVariable),
				os.Getenv(targetVariable),
			),
		)
	}

	os.Exit(m.Run())
}

// child applies the sandbox that it's asked for, and then makes one try.
func child(name, sandbox, link, target string) int {
	var err error

	switch sandbox {
	case "full":
		err = Apply(link)
	case "twice": // A process takes one sandbox, so the second is one that can't be applied.
		err = Apply(link)
		if err == nil {
			err = Apply(link)
		}
	}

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

func tries() map[string]func(string) error {
	return map[string]func(string) error{
		"nothing": func(string) error { return nil },
		"open":    func(path string) error { _, err := os.ReadFile(path); return err },
		"program": func(path string) error {
			command := exec.Command(path)
			command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stderr, os.Stderr

			return command.Run()
		},
		"listen-tcp": func(address string) error {
			_, err := new(net.ListenConfig).Listen(context.Background(), "tcp", address)

			return err
		},
		"listen-udp": func(address string) error {
			_, err := new(net.ListenConfig).ListenPacket(context.Background(), "udp", address)

			return err
		},
		"unix":    func(path string) error { return dial("unix", path) },
		"connect": func(address string) error { return dial("tcp", address) },
		// An address for documents, which answers nothing: any error but a refusal by the system passes.
		"outside-tcp": func(address string) error {
			err := dial("tcp", address)
			if errors.Is(err, syscall.EPERM) {
				return err
			}

			return nil
		},
	}
}

func dial(network, address string) error {
	dialer := net.Dialer{Timeout: time.Second} //nolint:exhaustruct_v5 // Defaults fit a try.

	conn, err := dialer.DialContext(context.Background(), network, address)
	if err != nil {
		return err
	}

	return conn.Close()
}

// attempt is one try in a process of its own, and returns what the process said.
func attempt(t *testing.T, name, sandbox, link, target string) string {
	t.Helper()

	command := exec.CommandContext(t.Context(), os.Args[0])
	command.Env = []string{
		tryVariable + "=" + name, sandboxVariable + "=" + sandbox, linkVariable + "=" + link,
		targetVariable + "=" + target,
	}

	said, _ := command.Output() // What it says tells how it went.

	return strings.TrimSpace(string(said))
}

// listeners are a TCP listener on loopback, and two Unix sockets in a folder of the test.
func listeners(t *testing.T) (string, string, string) {
	t.Helper()

	// Under /tmp, which is a link: the profile has to name what it leads to.
	folder, err := os.MkdirTemp("/tmp", "sandbox")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	listen := func(network, address string) string {
		listener, err := new(net.ListenConfig).Listen(t.Context(), network, address)
		if err != nil || listener == nil {
			t.Fatal(err)

			return ""
		}

		t.Cleanup(func() { _ = listener.Close() })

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

		return listener.Addr().String()
	}

	return listen("tcp", "127.0.0.1:0"), listen("unix", filepath.Join(folder, "link.sock")),
		listen("unix", filepath.Join(folder, "other.sock"))
}

// Safety: the sandbox refuses each of these, and each succeeds without it.
func TestTheSandboxRefuses(t *testing.T) {
	t.Parallel()

	tcp, link, other := listeners(t)
	file := filepath.Join(t.TempDir(), "file")

	err := os.WriteFile(file, []byte("x"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for name, one := range map[string]struct{ try, target string }{
		"open a file":         {"open", file},
		"start a program":     {"program", "/usr/bin/true"},
		"listen on TCP":       {"listen-tcp", "127.0.0.1:0"},
		"listen on UDP":       {"listen-udp", "127.0.0.1:0"},
		"another Unix socket": {"unix", other},
		"connect to loopback": {"connect", tcp},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if said := attempt(t, one.try, "", link, one.target); said != done {
				t.Fatalf("without the sandbox: %q", said)
			}

			if said := attempt(
				t,
				one.try,
				"full",
				link,
				one.target,
			); !strings.Contains(
				said,
				refused,
			) {
				t.Errorf("with the sandbox: %q", said)
			}
		})
	}
}

// Liveness: the link's socket and other computers stay within reach.
func TestTheSandboxLetsTheWorkOn(t *testing.T) {
	t.Parallel()

	_, link, _ := listeners(t)

	for name, one := range map[string]struct{ try, target string }{
		"nothing":          {"nothing", ""},
		"the model link":   {"unix", link},
		"another computer": {"outside-tcp", "192.0.2.1:443"},
	} {
		if said := attempt(t, one.try, "full", link, one.target); said != done {
			t.Errorf("%s: %q", name, said)
		}
	}
}

// Safety: the link's socket is within reach only when it's named.
func TestWithoutALinkNoUnixSocket(t *testing.T) {
	t.Parallel()

	_, link, _ := listeners(t)

	if said := attempt(t, "unix", "full", "", link); !strings.Contains(said, refused) {
		t.Errorf("got %q", said)
	}
}

// Safety: a sandbox that can't be applied is an error that says why, and nothing goes on.
func TestASandboxThatCantBeApplied(t *testing.T) {
	t.Parallel()

	for name, one := range map[string]struct{ sandbox, link, why string }{
		"sandbox_init refuses it": {"twice", "", errRefused.Error()},
		"no folder of the link":   {"full", "/nowhere/link.sock", "find the folder of the server's socket"},
	} {
		if said := attempt(
			t,
			"nothing",
			one.sandbox,
			one.link,
			"",
		); !strings.Contains(
			said,
			one.why,
		) {
			t.Errorf("%s: %q", name, said)
		}
	}
}

// Safety: a name server on this Mac is never asked, and a Mac with no other fails.
func TestReachable(t *testing.T) {
	t.Parallel()

	own := []netip.Prefix{netip.MustParsePrefix("192.168.1.7/24")}
	far, near := netip.MustParseAddr("192.168.1.1"), netip.MustParseAddr("192.168.1.7")
	loopback := netip.MustParseAddr("127.0.0.1")

	kept, err := Reachable([]netip.Addr{loopback, far, near}, own)
	if err != nil || len(kept) != 1 || kept[0] != far {
		t.Errorf("got %v and %v", kept, err)
	}

	for _, local := range []netip.Addr{loopback, near, netip.IPv6Loopback(), netip.IPv4Unspecified()} {
		_, err = Reachable([]netip.Addr{local}, own)
		if !errors.Is(err, errLocalNameServers) {
			t.Errorf("%s: got %v", local, err)
		}
	}

	kept, err = Reachable(nil, own)
	if err != nil || len(kept) != 0 {
		t.Errorf("none listed: got %v and %v", kept, err)
	}
}

// Safety: a path can't add a rule of its own to the profile.
func TestProfileQuotesThePath(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	text, err := profile(filepath.Join(folder, `a")) (allow default) (("`))
	if err != nil || !strings.Contains(text, `a\")) (allow default) ((\""))`) {
		t.Errorf("got %q and %v", text, err)
	}

	_, err = profile(filepath.Join(folder, "a\nb"))
	if !errors.Is(err, errLinkPath) {
		t.Errorf("got %v", err)
	}
}
