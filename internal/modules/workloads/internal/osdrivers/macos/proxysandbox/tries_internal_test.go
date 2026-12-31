// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

package proxysandbox

// Each try runs in a process of its own, with and without the sandbox. Without it, the try succeeds, so a failure with
// it is the sandbox's. No test listens on a network address of the Mac: its firewall would ask a person.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/egress"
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

// child applies the sandbox that it's asked for, and then makes one try. "full" may name, after a space, the one name
// server that the proxy was given.
func child(name, sandbox, link, target string) int {
	var err error

	kind, server, given := strings.Cut(sandbox, " ")

	switch kind {
	case "full":
		var servers []netip.AddrPort
		if given {
			servers = []netip.AddrPort{netip.MustParseAddrPort(server)}
		}

		err = Apply(link, servers, nil)
	case "twice": // A process takes one sandbox, so a second, other one can't be applied.
		err = Apply(link, nil, nil)
		if err == nil {
			err = Apply(link, []netip.AddrPort{netip.MustParseAddrPort("127.0.0.1:1")}, nil)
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
		"unix":     func(path string) error { return dial("unix", path) },
		"connect":  func(address string) error { return dial("tcp", address) },
		"datagram": datagram,
		// The target is the server's address, a space, and the name. The proxy asks its servers like this.
		"lookup": func(target string) error {
			server, name, _ := strings.Cut(target, " ")
			resolver := egress.NewResolver([]netip.AddrPort{netip.MustParseAddrPort(server)})

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			_, err := resolver.LookupNetIP(ctx, "ip4", name)

			return err
		},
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
	dialer := net.Dialer{Timeout: time.Second}

	conn, err := dialer.DialContext(context.Background(), network, address)
	if err != nil {
		return err
	}

	return conn.Close()
}

// datagram sends a query over UDP, and waits for its answer.
func datagram(address string) error {
	dialer := net.Dialer{Timeout: time.Second}

	conn, err := dialer.DialContext(context.Background(), "udp", address)
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	err = conn.SetDeadline(time.Now().Add(time.Second))
	if err != nil {
		return err
	}

	// A query for the type A of the root.
	_, err = conn.Write([]byte{0, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1})
	if err != nil {
		return err
	}

	_, err = conn.Read(make([]byte, 512))

	return err
}

// answerTo is a name server's answer to a query for an IPv4 address: 192.0.2.7. Over UDP, the answer for a name that
// starts with "tcp" is cut off, so that the resolver asks again over TCP.
func answerTo(query []byte, udp bool) []byte {
	const header, typeAndClass = 12, 4

	end := header
	for end < len(query) && query[end] != 0 {
		end += int(query[end]) + 1
	}

	end += 1 + typeAndClass
	if end > len(query) {
		return nil
	}

	answer := slices.Clone(query[:end])
	answer[2] |= 0x80 // A response.
	clear(answer[6:header])

	switch {
	case udp && bytes.HasPrefix(query[header+1:], []byte("tcp")):
		answer[2] |= 0x02 // Cut off.
	case answer[end-typeAndClass+1] == 1: // The type A.
		answer[7] = 1 // One answer: the question's name, A, IN, one second, four bytes.
		answer = append(answer, 0xc0, header, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4, 192, 0, 2, 7)
	}

	return answer
}

// nameServer is a name server on a free port of a loopback address, over UDP and TCP.
func nameServer(t *testing.T, host string) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", net.JoinHostPort(host, "0"))
	if err != nil || listener == nil {
		t.Fatal(err)

		return ""
	}

	t.Cleanup(func() { _ = listener.Close() })

	address := listener.Addr().String()

	packets, err := new(net.ListenConfig).ListenPacket(t.Context(), "udp", address)
	if err != nil || packets == nil {
		t.Fatal(err)

		return ""
	}

	t.Cleanup(func() { _ = packets.Close() })

	go func() {
		buffer := make([]byte, 512)

		for {
			size, from, err := packets.ReadFrom(buffer)
			if err != nil {
				return
			}

			_, _ = packets.WriteTo(answerTo(buffer[:size], true), from)
		}
	}()

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go answerStream(conn)
		}
	}()

	return address
}

// answerStream answers the queries of one TCP connection, each after its length.
func answerStream(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	for {
		var length uint16

		err := binary.Read(conn, binary.BigEndian, &length)
		if err != nil {
			return
		}

		query := make([]byte, length)

		_, err = io.ReadFull(conn, query)
		if err != nil {
			return
		}

		answer := answerTo(query, false)

		_, err = conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(answer))), answer...))
		if err != nil {
			return
		}
	}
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
	resolved := Resolve(link)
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
		// The link is under /tmp, which leads elsewhere. So the proxy dials the path that Resolve returns.
		"a link of a folder": {"unix", link},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if said := attempt(t, one.try, "", resolved, one.target); said != done {
				t.Fatalf("without the sandbox: %q", said)
			}

			if said := attempt(
				t,
				one.try,
				"full",
				resolved,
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
		"the model link":   {"unix", Resolve(link)},
		"another computer": {"outside-tcp", "192.0.2.1:443"},
	} {
		if said := attempt(t, one.try, "full", Resolve(link), one.target); said != done {
			t.Errorf("%s: %q", name, said)
		}
	}
}

// Safety: the link's socket is within reach only when it's named.
func TestWithoutALinkNoUnixSocket(t *testing.T) {
	t.Parallel()

	_, link, _ := listeners(t)

	if said := attempt(t, "unix", "full", "", Resolve(link)); !strings.Contains(said, refused) {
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

// Liveness and safety: the proxy reaches a name server that it's given on this Mac, over UDP and TCP, and nothing else
// on loopback.
func TestANameServerOnThisMac(t *testing.T) {
	t.Parallel()

	for _, host := range []string{"127.0.0.1", "::1"} {
		t.Run(host, func(t *testing.T) {
			t.Parallel()

			given, other := nameServer(t, host), nameServer(t, host)
			sandbox := "full " + given

			for try, target := range map[string]string{
				"connect":  given,
				"datagram": given,
				"lookup":   given + " udp.example.test.",
			} {
				if said := attempt(t, try, sandbox, "", target); said != done {
					t.Errorf("%s of %s: %q", try, target, said)
				}
			}

			if said := attempt(t, "lookup", sandbox, "", given+" tcp.example.test."); said != done {
				t.Errorf("a lookup over TCP: %q", said)
			}

			for try, target := range map[string]string{
				"connect":  other,
				"datagram": other,
				"lookup":   other + " udp.example.test.",
			} {
				if said := attempt(t, try, "", "", target); said != done {
					t.Errorf("%s of %s without the sandbox: %q", try, target, said)
				}

				if said := attempt(t, try, sandbox, "", target); !strings.Contains(said, refused) {
					t.Errorf("%s of a port that wasn't given: %q", try, said)
				}
			}

			// Without the server's address, the sandbox refuses it too.
			if said := attempt(t, "datagram", "full", "", given); !strings.Contains(said, refused) {
				t.Errorf("a server that wasn't given: %q", said)
			}
		})
	}
}

// Safety: only a name server on this Mac opens a port of it, once for each port.
func TestProfileAllowsThePortsOfNameServersOnThisMac(t *testing.T) {
	t.Parallel()

	own := []netip.Prefix{netip.MustParsePrefix("203.0.113.7/24")}
	far := netip.MustParseAddrPort("203.0.113.1:5300")

	text, err := profile("", []netip.AddrPort{far}, own)
	if err != nil || text != rules {
		t.Errorf("a name server elsewhere: got %q and %v", text, err)
	}

	for _, local := range []string{
		"127.0.0.1:53", "127.0.0.2:53", "[::1]:53", "0.0.0.0:53", "203.0.113.7:53", "[::ffff:203.0.113.7]:53",
	} {
		server := netip.MustParseAddrPort(local)

		text, err = profile("", []netip.AddrPort{far, server, server}, own)
		if err != nil || strings.Count(text, `"localhost:53"`) != 2 || strings.Contains(text, "5300") {
			t.Errorf("%s: got %q and %v", local, text, err)
		}
	}
}

// The path that the proxy dials has no link in its folders, and one that can't be read stays as it is.
func TestResolve(t *testing.T) {
	t.Parallel()

	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	linked := filepath.Join(folder, "linked")

	err = os.Symlink(folder, linked)
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{
		filepath.Join(linked, "link.sock"): filepath.Join(folder, "link.sock"),
		"/nowhere/link.sock":               "/nowhere/link.sock",
		"":                                 "",
	} {
		if got := Resolve(path); got != want {
			t.Errorf("%q: got %q", path, got)
		}
	}
}

// Safety: a path can't add a rule of its own to the profile.
func TestProfileQuotesThePath(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	text, err := profile(filepath.Join(folder, `a")) (allow default) (("`), nil, nil)
	if err != nil || !strings.Contains(text, `a\")) (allow default) ((\""))`) {
		t.Errorf("got %q and %v", text, err)
	}

	_, err = profile(filepath.Join(folder, "a\nb"), nil, nil)
	if !errors.Is(err, errLinkPath) {
		t.Errorf("got %v", err)
	}
}
