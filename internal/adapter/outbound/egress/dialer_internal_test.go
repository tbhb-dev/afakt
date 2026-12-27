// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/domain/network"
)

// Safety property: Dial opens no connection to an address that its policy
// refuses, however the target is written and whatever the resolver does.
// Liveness property: Dial returns within its Timeout, and an address that never
// answers leaves time for the next one.

const (
	remoteV4 = "93.184.216.34"
	remoteV6 = "2606:2800:220:1::1"
	inside   = "10.0.0.1"
)

var errFake = errors.New("fake failure")

func noNetworks() ([]netip.Prefix, error) { return nil, nil }

type lookup func(host string) ([]netip.Addr, error)

func (l lookup) LookupNetIP(
	_ context.Context,
	_, host string,
) ([]netip.Addr, error) {
	return l(host)
}

func answer(addrs string) lookup {
	return func(string) ([]netip.Addr, error) {
		var parsed []netip.Addr
		for a := range strings.FieldsSeq(addrs) {
			parsed = append(parsed, netip.MustParseAddr(a))
		}

		return parsed, nil
	}
}

// offline returns a Dialer whose attempts only record their address.
func offline(resolver lookup, model ModelDial) (*Dialer, *[]netip.AddrPort) {
	dialer := New(Config{NewPolicy(noNetworks), model, resolver, 0})
	attempts := new([]netip.AddrPort)
	dialer.connect = func(_ context.Context, addr netip.AddrPort) (Conn, error) {
		*attempts = append(*attempts, addr)

		return &net.TCPConn{}, nil
	}

	return dialer, attempts
}

// refuse checks that Dial gives want, and that nothing got an attempt.
func refuse(t *testing.T, resolver lookup, name string, port uint16, want error) {
	t.Helper()

	dialer, attempts := offline(resolver, nil)

	conn, err := dialer.Dial(t.Context(), name, port)
	if conn != nil || !errors.Is(err, want) || len(*attempts) != 0 {
		t.Errorf("Dial(%q) = %v, %v, attempts %v, want %v", name, conn, err, *attempts, want)
	}
}

// unused is a resolver for targets that Dial must not look up.
func unused(t *testing.T) lookup {
	t.Helper()

	return func(host string) ([]netip.Addr, error) {
		t.Errorf("looked up %q", host)

		return nil, errFake
	}
}

func TestDialRefused(t *testing.T) {
	t.Parallel()

	for addr := range strings.FieldsSeq(`127.0.0.1 0.0.0.0 10.0.0.1 172.16.0.1 192.168.0.1
		100.64.0.1 169.254.169.254 168.63.129.16 224.0.0.1 255.255.255.255 ::1 :: fc00::1 fe80::1
		ff02::1 2002:a00:1:: ::ffff:127.0.0.1 ::FFFF:10.0.0.1 64:ff9b::10.0.0.1 127.0.0.1.`) {
		refuse(t, unused(t), addr, 443, network.ErrDenied)
		refuse(t, answer(strings.TrimSuffix(addr, ".")), "some.example", 443, network.ErrDenied)
	}

	// Each system's resolver reads these differently, so its answer decides.
	for name := range strings.FieldsSeq("localhost 127.1 2130706433 0x7f000001 0177.0.0.1") {
		refuse(t, answer("127.0.0.1"), name, 443, network.ErrDenied)
	}

	for _, name := range []string{
		"", ".", ".a.com", "a..com", "a.com..", "a b.com", "a.com\n", "fe80::1%eth0", "a%2e.com",
	} {
		refuse(t, unused(t), name, 443, network.ErrInvalidTarget)
	}

	refuse(t, unused(t), "a.com", 0, network.ErrInvalidTarget)
	refuse(t, answer(""), "a.com", 443, errNoAddress)
	refuse(t, answer("fe80::1%eth0"), "a.com", 443, network.ErrDenied)
	refuse(t, answer(remoteV4+" "+inside), "a.com", 443, network.ErrDenied)
	refuse(t, answer(inside+" "+remoteV4), "a.com", 443, network.ErrDenied)
	refuse(t, func(string) ([]netip.Addr, error) { return nil, errFake }, "a.com", 443, errFake)
}

func TestDialInternal(t *testing.T) {
	t.Parallel()

	model := &net.TCPConn{}

	var failure error

	dialer, attempts := offline(
		unused(t),
		func(_ context.Context, n string, p uint16) (Conn, error) {
			if n != modelName || p != 443 {
				t.Errorf("Model(%q, %d)", n, p)
			}

			return model, failure
		},
	)

	// The result of Model is the result of Dial, also when it's an error.
	for name, want := range map[string]error{"llm.afakt.internal": nil, "LLM.Afakt.INTERNAL.": errFake} {
		failure = want

		conn, err := dialer.Dial(t.Context(), name, 443)
		if conn != model || !errors.Is(err, want) || len(*attempts) != 0 {
			t.Errorf("Dial(%q) = %v, %v, attempts %v", name, conn, err, *attempts)
		}
	}

	for name, port := range map[string]uint16{
		"afakt.internal": 443, "API.afakt.internal.": 443, "a.llm.afakt.internal": 443,
		modelName: 80,
	} {
		_, err := dialer.Dial(t.Context(), name, port)
		if !errors.Is(err, network.ErrDenied) {
			t.Errorf("Dial(%q, %d) = %v, want ErrDenied", name, port, err)
		}
	}

	refuse(t, unused(t), modelName, 443, network.ErrDenied) // no Model
}

func TestDialResolvesOnce(t *testing.T) {
	t.Parallel()

	var hosts []string

	answers := []string{remoteV4, inside}
	dialer, attempts := offline(func(host string) ([]netip.Addr, error) {
		hosts = append(hosts, host)

		return answer(answers[len(hosts)-1])(host)
	}, nil)

	_, first := dialer.Dial(t.Context(), "Changing.Example.", 8443)
	_, second := dialer.Dial(t.Context(), "changing.example", 8443)

	checked := []netip.AddrPort{netip.MustParseAddrPort(remoteV4 + ":8443")}
	if first != nil || !errors.Is(second, network.ErrDenied) || !slices.Equal(*attempts, checked) ||
		!slices.Equal(hosts, []string{"changing.example", "changing.example"}) {
		t.Errorf("Dial = %v, then %v, attempts %v, lookups %v", first, second, *attempts, hosts)
	}

	dialer, literals := offline(unused(t), nil)
	_, four := dialer.Dial(t.Context(), remoteV4, 22)
	_, six := dialer.Dial(t.Context(), remoteV6, 23)

	want := []netip.AddrPort{
		netip.MustParseAddrPort(remoteV4 + ":22"),
		netip.MustParseAddrPort("[" + remoteV6 + "]:23"),
	}
	if four != nil || six != nil || !slices.Equal(*literals, want) {
		t.Errorf("Dial = %v and %v, attempts %v", four, six, *literals)
	}
}

// Only the address answers ever answers. The others stall.
func TestDialDeadline(t *testing.T) {
	t.Parallel()

	both := remoteV4 + " " + remoteV6
	ten := strings.Repeat(remoteV4+" ", 10)
	late, never := context.DeadlineExceeded, time.Hour

	for name, test := range map[string]struct {
		addrs, answers     string
		lookup, stop, took time.Duration
		attempts           int
		want               error
	}{
		"IPv6 after IPv4": {both, remoteV6, 0, never, 5 * time.Second, 2, nil},
		"IPv4 after IPv6": {remoteV6 + " " + remoteV4, remoteV4, 0, never, 5 * time.Second, 2, nil},
		"none":            {both, "", 0, never, 10 * time.Second, 2, late},
		"minimum share":   {ten, "", 0, never, 10 * time.Second, 5, late},
		"slow lookup":     {ten, "", 9 * time.Second, never, 10 * time.Second, 1, late},
		"cancellation":    {both, "", 0, time.Second, time.Second, 1, context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				dialer, _ := offline(func(host string) ([]netip.Addr, error) {
					time.Sleep(test.lookup)

					return answer(test.addrs)(host)
				}, nil)
				attempts := 0
				dialer.connect = func(ctx context.Context, addr netip.AddrPort) (Conn, error) {
					attempts++

					if addr.Addr().String() == test.answers {
						return &net.TCPConn{}, nil
					}

					<-ctx.Done()

					return nil, ctx.Err()
				}

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				time.AfterFunc(test.stop, cancel)

				start := time.Now()
				_, err := dialer.Dial(ctx, "slow.example", 443)

				took := time.Since(start)
				if !errors.Is(err, test.want) || took != test.took || attempts != test.attempts {
					t.Errorf("Dial = %v after %v and %d attempts", err, took, attempts)
				}
			})
		})
	}
}

// Real sockets: the zero Config refuses loopback, both in Dial and in the
// control callback, and the listener would see a connection that got through.
// A failure to set up panics, because nilaway doesn't see that t.Fatal ends.
func TestDialLoopback(t *testing.T) {
	t.Parallel()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}

	defer func() { _ = listener.Close() }()

	addr := netip.MustParseAddrPort(listener.Addr().String())

	dialer := New(Config{nil, nil, nil, 0})
	_, first := dialer.Dial(t.Context(), "127.0.0.1", addr.Port())

	_, second := dialer.connect(t.Context(), addr)
	if !errors.Is(first, network.ErrDenied) || !errors.Is(second, network.ErrDenied) {
		t.Fatalf("Dial = %v, connect = %v, want ErrDenied", first, second)
	}

	dialer.check = func(netip.AddrPort) error { return nil }

	conn, err := dialer.Dial(t.Context(), "127.0.0.1", addr.Port())
	if err != nil {
		panic(err)
	}

	defer func() { _ = conn.Close() }()

	server, err := listener.Accept()
	if err != nil {
		panic(err)
	}

	defer func() { _ = server.Close() }()

	_, tcp := conn.(*net.TCPConn)
	if !tcp || server.RemoteAddr().String() != conn.LocalAddr().String() {
		t.Errorf("Dial gave a %T, and the listener saw %v first", conn, server.RemoteAddr())
	}

	_, sent := io.WriteString(conn, "ping")
	closed := conn.CloseWrite()
	request, read := io.ReadAll(server)
	_, answered := io.WriteString(server, "pong")
	ended := server.Close()
	response, received := io.ReadAll(conn)

	err = errors.Join(sent, closed, read, answered, ended, received)
	if err != nil || string(request)+string(response) != "pingpong" {
		t.Errorf("got %q and %q, %v", request, response, err)
	}
}

// The host gets the target's addresses after the first checks and before the
// socket connects, so only the control callback can refuse. Its refusal ends
// the attempts. It also allows no network but TCP, and no unclear address.
func TestControl(t *testing.T) {
	t.Parallel()

	calls := 0
	dialer := New(Config{NewPolicy(func() ([]netip.Prefix, error) {
		calls++
		if calls <= 2 {
			return nil, nil
		}

		return []netip.Prefix{
			netip.MustParsePrefix(remoteV4 + "/32"),
			netip.MustParsePrefix(remoteV6 + "/128"),
		}, nil
	}), nil, answer(remoteV4 + " " + remoteV6), 0})

	_, err := dialer.Dial(t.Context(), "a.com", 443)

	var failed *net.OpError
	if !errors.Is(err, network.ErrDenied) || !errors.As(err, &failed) || calls != 3 {
		t.Errorf("Dial = %v after %d checks, want ErrDenied from the first socket", err, calls)
	}

	for family, address := range map[string]string{"udp4": remoteV4 + ":443", "tcp6": "unclear"} {
		err := dialer.control(t.Context(), family, address, nil)
		if !errors.Is(err, network.ErrDenied) {
			t.Errorf("control(%s, %s) = %v, want ErrDenied", family, address, err)
		}
	}
}

func TestDialAllowed(t *testing.T) {
	t.Parallel()

	const allowedIP = "10.0.0.5"

	target := netip.MustParseAddrPort(allowedIP + ":5432")
	for _, test := range []struct {
		name, dial, resolve string
		port                uint16
		want                []netip.AddrPort
		err                 error
	}{
		{"literal", allowedIP, "", 5432, []netip.AddrPort{target}, nil},
		{"name", "db.example", allowedIP, 5432, []netip.AddrPort{target}, nil},
		{"public", remoteV4, "", 443, []netip.AddrPort{netip.MustParseAddrPort(remoteV4 + ":443")}, nil},
		{"other port", allowedIP, "", 5433, nil, network.ErrDenied},
		{"other addr", "10.0.0.6", "", 5432, nil, network.ErrDenied},
		{"mixed", "db.example", allowedIP + " 10.0.0.6", 5432, nil, network.ErrDenied},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				dialer := New(Config{NewPolicy(noNetworks, target), nil, answer(test.resolve), 0})

				var got []netip.AddrPort

				dialer.connect = func(_ context.Context, addr netip.AddrPort) (Conn, error) {
					got = append(got, addr)

					return &net.TCPConn{}, nil
				}
				start := time.Now()
				_, err := dialer.Dial(t.Context(), test.dial, test.port)

				if !errors.Is(err, test.err) || !slices.Equal(got, test.want) ||
					time.Since(start) != 0 {
					t.Errorf("Dial(%s:%d) = %v, attempts=%v, elapsed=%v",
						test.dial, test.port, err, got, time.Since(start))
				}
			})
		})
	}
}
