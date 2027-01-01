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
	"log/slog"
	"math"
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

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/lookups"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

const (
	tryVariable     = "PROXYSANDBOX_TRY"
	sandboxVariable = "PROXYSANDBOX_SANDBOX"
	targetVariable  = "PROXYSANDBOX_TARGET"
	linkVariable    = "PROXYSANDBOX_LINK"
	done            = "the try got done"
	refused         = "operation not permitted"
	// The tries that more than one test makes.
	nothingTry, openTry, unixTry, connectTry, datagramTry, lookupTry = "nothing", "open", "unix", "connect",
		"datagram", "lookup"
	// zone is the time zone of each try's process, far from UTC, and zoneName its name there.
	zone, zoneName = "Asia/Tokyo", "JST"
	// noLink is the socket of a server in a folder that isn't there.
	noLink = "/nowhere/link.sock"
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
		nothingTry: func(string) error { return nil },
		openTry:    open,
		"program":  start,
		"listen-tcp": func(address string) error {
			_, err := new(net.ListenConfig).Listen(context.Background(), "tcp", address)

			return wrap("listen", err)
		},
		"listen-udp": func(address string) error {
			_, err := new(net.ListenConfig).ListenPacket(context.Background(), "udp", address)

			return wrap("listen", err)
		},
		unixTry:      func(path string) error { return dial("unix", path) },
		connectTry:   func(address string) error { return dial("tcp", address) },
		datagramTry:  datagram,
		lookupTry:    lookup,
		"local-time": inZone,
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

var errZone = errors.New("local time is in another zone")

// inZone fails unless local time is in the zone of that name. Go reads the zone's file at the first use of local time.
func inZone(name string) error {
	got, _ := time.Now().Zone()
	if got != name {
		return fmt.Errorf("%w: %s", errZone, got)
	}

	return nil
}

func wrap(step string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", step, err)
}

// open reads the file at path. The root keeps the name from leading anywhere else.
func open(path string) error {
	folder, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return wrap("open the folder", err)
	}

	defer func() { _ = folder.Close() }()

	_, err = folder.ReadFile(filepath.Base(path))

	return wrap("read", err)
}

// runnable is the program at path, ready to run.
func runnable(path string) *exec.Cmd {
	command := new(exec.Cmd)
	command.Path = path
	command.Args = []string{path}

	return command
}

func start(path string) error {
	command := runnable(path)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stderr, os.Stderr

	return wrap("run", command.Run())
}

// lookup asks for a name through the workload proxy's resolver. The target is the server's address, a space, and the name.
func lookup(target string) error {
	server, name, _ := strings.Cut(target, " ")
	policy := egress.NewPolicy(func() ([]netip.Prefix, error) { return nil, nil })
	resolver := lookups.New(lookups.Config{
		Servers: []netip.AddrPort{netip.MustParseAddrPort(server)},
		Check:   func(address netip.Addr) error { return policy.Check(netip.AddrPortFrom(address, 0)) },
		Log:     slog.New(slog.DiscardHandler),
	})

	_, err := resolver.LookupNetIP(context.Background(), "ip", name)

	return wrap("look up", err)
}

func dial(network, address string) error {
	dialer := new(net.Dialer)
	dialer.Timeout = time.Second

	conn, err := dialer.DialContext(context.Background(), network, address)
	if err != nil {
		return wrap("dial", err)
	}

	return wrap("close", conn.Close())
}

// datagram sends a query over UDP, and waits for its answer.
func datagram(address string) error {
	dialer := new(net.Dialer)
	dialer.Timeout = time.Second

	conn, err := dialer.DialContext(context.Background(), "udp", address)
	if err != nil {
		return wrap("dial", err)
	}

	defer func() { _ = conn.Close() }()

	err = conn.SetDeadline(time.Now().Add(time.Second))
	if err != nil {
		return wrap("set the deadline", err)
	}

	// A query for the type A of the root.
	_, err = conn.Write([]byte{0, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1})
	if err != nil {
		return wrap("send", err)
	}

	_, err = conn.Read(make([]byte, 512))

	return wrap("receive", err)
}

// answerTo returns an IPv4 address that passes the egress policy. Over UDP, the answer for a name that starts with
// "tcp" is cut off, so that the resolver asks again over TCP.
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
		answer = append(answer, 0xc0, header, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4, 93, 184, 216, 34)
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

		size := len(answer)
		if size > math.MaxUint16 {
			return
		}

		_, err = conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(size)), answer...))
		if err != nil {
			return
		}
	}
}

// attempt is one try in a process of its own, and returns what the process said.
func attempt(t *testing.T, name, sandbox, link, target string) string {
	t.Helper()

	command := runnable(os.Args[0])
	command.Env = []string{
		tryVariable + "=" + name, sandboxVariable + "=" + sandbox, linkVariable + "=" + link,
		targetVariable + "=" + target, "TZ=" + zone,
	}

	said, _ := command.Output() // What it says tells how it went.

	return strings.TrimSpace(string(said))
}

// linkedFolder is a short folder under /tmp, which is a link: the profile has to name what it leads to.
func linkedFolder() (string, error) {
	folder, err := os.MkdirTemp("/tmp", "sandbox")

	return folder, wrap("make a folder", err)
}

// listeners are a TCP listener on loopback, and two Unix sockets in a folder of the test.
func listeners(t *testing.T) (string, string, string) {
	t.Helper()

	folder, err := linkedFolder()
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
		"open a file":         {openTry, file},
		"start a program":     {"program", "/usr/bin/true"},
		"listen on TCP":       {"listen-tcp", "127.0.0.1:0"},
		"listen on UDP":       {"listen-udp", "127.0.0.1:0"},
		"another Unix socket": {unixTry, other},
		"connect to loopback": {connectTry, tcp},
		// The link is under /tmp, which leads elsewhere. So the proxy dials the path that Resolve returns.
		"a link of a folder": {unixTry, link},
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
		"nothing":          {nothingTry, ""},
		"the model link":   {unixTry, Resolve(link)},
		"local time":       {"local-time", zoneName},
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

	if said := attempt(t, unixTry, "full", "", Resolve(link)); !strings.Contains(said, refused) {
		t.Errorf("got %q", said)
	}
}

// Safety: a sandbox that can't be applied is an error that says why, and nothing goes on.
func TestASandboxThatCantBeApplied(t *testing.T) {
	t.Parallel()

	for name, one := range map[string]struct{ sandbox, link, why string }{
		"sandbox_init refuses it": {"twice", "", errRefused.Error()},
		"no folder of the link":   {"full", noLink, "find the folder of the server's socket"},
	} {
		if said := attempt(
			t,
			nothingTry,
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
			reaches(t, "full "+given, given)
			keepsOut(t, "full "+given, other)

			// Without the server's address, the sandbox refuses it too.
			said := attempt(t, datagramTry, "full", "", given)
			if !strings.Contains(said, refused) {
				t.Errorf("a server that wasn't given: %q", said)
			}
		})
	}
}

// reaches fails the test unless each way to the name server at address works in the sandbox.
func reaches(t *testing.T, sandbox, address string) {
	t.Helper()

	for _, one := range []struct{ try, target string }{
		{connectTry, address},
		{datagramTry, address},
		{lookupTry, address + " udp.example.test."},
		{lookupTry, address + " tcp.example.test."}, // Answered over TCP only.
	} {
		if said := attempt(t, one.try, sandbox, "", one.target); said != done {
			t.Errorf("%s of %s: %q", one.try, one.target, said)
		}
	}
}

// keepsOut fails the test unless the sandbox refuses each way to the name server at address, which works without it.
func keepsOut(t *testing.T, sandbox, address string) {
	t.Helper()

	for _, one := range []struct{ try, target string }{
		{connectTry, address},
		{datagramTry, address},
		{lookupTry, address + " udp.example.test."},
	} {
		if said := attempt(t, one.try, "", "", one.target); said != done {
			t.Errorf("%s of %s without the sandbox: %q", one.try, one.target, said)
		}

		if said := attempt(t, one.try, sandbox, "", one.target); !strings.Contains(said, refused) {
			t.Errorf("%s of a port that wasn't given: %q", one.try, said)
		}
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
		if err != nil || strings.Count(text, `"localhost:53"`) != 2 ||
			strings.Contains(text, "5300") {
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
		noLink:                             noLink,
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
