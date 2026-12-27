// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// testVM is a VM whose port is in memory. Its guest uses the real end of the
// connection.
type testVM struct {
	net.Listener // none: nobody asks for the address

	conns       chan net.Conn
	gone        chan struct{} // closes with the port
	once        sync.Once
	credentials shared.Guest
	config      supervisor.Config
	signed      int
	cancel      context.CancelFunc // ends the wait of Start
	codes       []int

	sequence string
	calls    hostconn.Calls
	flaky    bool                   // the guest loses its first connection
	deaf     int                    // how many of the first requests it loses
	session  chan *hostconn.Session // the guest's, once it has signed in
	started  chan guestv1.RequestId // of each container.start

	until atomic.Pointer[time.Time] // when the guest reads again
	room  int                       // how much arrives until then
}

func answer[P, R any](result R) func(context.Context, P) (R, error) {
	return func(context.Context, P) (R, error) { return result, nil }
}

// hang answers only once nobody waits anymore.
//
//nolint:ireturn,unparam // the signature of a call
func hang[P, R any](ctx context.Context, _ P) (R, error) {
	var none R

	<-ctx.Done()

	return none, context.Canceled
}

func newMachine(t *testing.T) *testVM {
	t.Helper()

	host, credentials, err := shared.New()
	if err != nil {
		panic(err)
	}

	machine := &testVM{ //nolint:exhaustruct_v5 // the rest starts at zero
		room:  200_000,
		conns: make(chan net.Conn), gone: make(chan struct{}), credentials: credentials,
		sequence: filepath.Join(t.TempDir(), "sequence"),
		session:  make(chan *hostconn.Session, 1), started: make(chan guestv1.RequestId, 1),
	}
	machine.until.Store(new(time.Time))

	security := guestv1.Security{Exec: guestv1.TaskSecurity{Landlock: "none"}, Main: nil}
	machine.calls = hostconn.Calls{ //nolint:exhaustruct_v5 // what Start calls
		SyncClock: answer[guestv1.SyncClockParams](guestv1.SyncClockResult{}),
		ContainerCreate: answer[guestv1.ContainerCreateParams](
			guestv1.ContainerCreateResult{Applied: security},
		),
		ContainerStart: func(
			ctx context.Context, _ guestv1.ContainerStartParams,
		) (guestv1.ContainerStartResult, error) {
			machine.started <- hostconn.RequestID(ctx)

			return guestv1.ContainerStartResult{Started: true}, nil
		},
	}
	machine.config = supervisor.Config{ //nolint:exhaustruct_v5 // no OnAttach
		Host: host, SignedIn: func() { machine.signed++ },
		Exited: func(code int) { machine.codes = append(machine.codes, code) },
		Create: guestv1.ContainerCreateParams{ //nolint:exhaustruct_v5 // the required ones
			Name: "main", Disk: "image", Digest: "sha256:" + strings.Repeat("0", 64),
			User: "1000:1000", Hold: true, Security: security,
		},
	}

	return machine
}

func (m *testVM) Accept() (net.Conn, error) {
	select {
	case conn := <-m.conns:
		return conn, nil
	case <-m.gone:
		return nil, net.ErrClosed
	}
}

// Close ends a blocked Accept at once, and gives its caller time to act before
// Close returns.
func (m *testVM) Close() error {
	m.once.Do(func() { close(m.gone) })
	time.Sleep(time.Millisecond)

	return nil
}

func (m *testVM) dial(context.Context) (net.Conn, error) {
	near, far := net.Pipe()

	select {
	case m.conns <- far:
		if m.flaky {
			m.flaky = false
			_ = near.Close()
		}

		arrived := make(queue, m.room)

		go func() { _, _ = io.Copy(arrived, near); close(arrived) }()

		return pausing{near, m, arrived}, nil
	case <-m.gone:
		return nil, net.ErrClosed
	}
}

// queue is a VM's buffer for what the guest hasn't read.
type queue chan byte

func (q queue) Write(data []byte) (int, error) {
	for _, next := range data {
		q <- next
	}

	return len(data), nil
}

// pausing is the guest's end of a connection, which reads nothing while the guest
// is paused.
type pausing struct {
	net.Conn

	machine *testVM
	arrived queue
}

func (p pausing) Read(data []byte) (int, error) {
	next, ok := <-p.arrived
	time.Sleep(time.Until(*p.machine.until.Load()))

	if !ok {
		return 0, io.EOF
	}

	return copy(data, []byte{next}), nil
}

// raw connects as the guest does, and then sends data and nothing else.
func (m *testVM) raw(ctx context.Context, data string) {
	near, far := net.Pipe()
	m.conns <- far

	conn, err := m.credentials.Connect(ctx, near)
	if err != nil {
		panic(err)
	}

	go func() { _, _ = io.Copy(io.Discard, conn) }()

	_, _ = io.WriteString(conn, data)
	_ = conn.Close()
}

func (m *testVM) client(dial func(context.Context) (net.Conn, error)) hostconn.Config {
	return hostconn.Config{Guest: m.credentials, Dial: dial, SequenceFile: m.sequence}
}

// boot signs the guest in, and answers the host until the session is over.
func (m *testVM) boot(ctx context.Context) {
	session, err := hostconn.Connect(ctx, m.client(m.dial))
	if err != nil {
		return // the test has ended
	}

	for range m.deaf {
		_, _ = session.Receive()
	}

	m.session <- session

	_ = session.Serve(ctx, m.calls)
}

// connect boots the guest, and ends the context of Start after that.
func (m *testVM) connect(t *testing.T) (*supervisor.Guest, *hostconn.Session) {
	t.Helper()

	go m.boot(t.Context())

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	guest, err := supervisor.Start(ctx, m, m.config)
	if err != nil || guest == nil || m.signed != 1 {
		panic(fmt.Sprintf("signed in %d times: %v", m.signed, err))
	}

	t.Cleanup(guest.Close) // it also works after the end

	return guest, <-m.session
}

func isOver(guest *supervisor.Guest) bool {
	synctest.Wait()

	select {
	case <-guest.Ended():
		return true
	default:
		return false
	}
}

func TestOneSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := newMachine(t)
		spare, accepted := net.Pipe()

		go func() { machine.conns <- accepted }()

		synctest.Wait() // so that Start accepts it before the guest's own connection

		guest, session := machine.connect(t)
		_, late := machine.dial(t.Context())

		// Another guest with this boot's certificates, and a newer number.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, second := hostconn.Connect(ctx, machine.client(
			func(context.Context) (net.Conn, error) { return spare, nil },
		))

		time.Sleep(time.Hour)

		if !errors.Is(late, net.ErrClosed) || second == nil || isOver(guest) {
			t.Fatalf("new connection: %v, second guest: %v, first: %v", late, second, guest.Err())
		}

		// The host still answers, and it opens no tunnel.
		_, err := session.Dial(t.Context(), "model.test", 443)
		if err == nil || err.Error() != "CONNECT refused: 502" {
			t.Errorf("tunnel: %v", err)
		}
	})
}

// upstream is the other side of a tunnel.
type upstream struct{ net.Conn }

func (u upstream) CloseWrite() error { return u.Close() } //nolint:wrapcheck // as it is

// dialFunc is a function that connects a tunnel, as a [guestconn.Dialer].
type dialFunc func(ctx context.Context, name string, port uint16) (guestconn.Conn, error)

func (d dialFunc) Dial(ctx context.Context, name string, port uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	return d(ctx, name, port)
}

// Without a Dial, and with one that refuses, the guest gets the same status and
// no reason, however often it asks. The session goes on.
func TestTunnelsRefused(t *testing.T) {
	t.Parallel()

	for name, dial := range map[string]guestconn.Dialer{
		"no Dial": nil,
		"denied": dialFunc(func(context.Context, string, uint16) (guestconn.Conn, error) {
			return nil, new(egress.Policy).Check(netip.MustParseAddrPort("10.0.0.1:443"))
		}),
	} {
		synctest.Test(t, func(t *testing.T) {
			machine := newMachine(t)
			machine.config.Dial = dial
			guest, session := machine.connect(t)

			for range 2 {
				_, err := session.Dial(t.Context(), "intranet.test", 443)
				if err == nil || err.Error() != "CONNECT refused: 502" || isOver(guest) {
					t.Errorf("%s: tunnel: %v, session: %v", name, err, guest.Err())
				}
			}
		})
	}
}

func TestTunnel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		near, far := net.Pipe()
		machine, asked := newMachine(t), make(chan string, 1)
		machine.config.Dial = dialFunc(func(
			_ context.Context, name string, port uint16,
		) (guestconn.Conn, error) {
			asked <- fmt.Sprint(name, " ", port)

			return upstream{near}, nil
		})
		guest, session := machine.connect(t)

		tunnel, err := session.Dial(t.Context(), "LLM.Test.", 8443)
		if err != nil || tunnel == nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		sent, answered := make([]byte, 2), make([]byte, 2)
		_, up := tunnel.Write([]byte("up"))
		_, received := io.ReadFull(far, sent)
		_, down := far.Write([]byte("ok"))
		_, read := io.ReadFull(tunnel, answered)

		err = errors.Join(up, received, down, read)
		got := <-asked + " " + string(sent) + " " + string(answered)

		if err != nil || got != "LLM.Test. 8443 up ok" {
			t.Errorf("got %q: %v", got, err)
		}

		guest.Close()

		_, outside := far.Read(sent)
		_, inside := tunnel.Read(sent)

		if !errors.Is(outside, io.EOF) || inside == nil {
			t.Errorf("after Close: %v outside, %v in the guest", outside, inside)
		}
	})
}

const lostSession = "guest connection lost: the guest's kernel or its own program may have crashed"

func TestEndedSession(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		end  func(*supervisor.Guest, *hostconn.Session)
		want error
	}{
		"lost": {func(_ *supervisor.Guest, session *hostconn.Session) {
			_ = session.Close()
		}, guestconn.ErrLost},
		"violation": {func(_ *supervisor.Guest, session *hostconn.Session) {
			_ = session.Send([]byte("[]"))
		}, guestconn.ErrViolation},
		"Close": {func(guest *supervisor.Guest, _ *hostconn.Session) { guest.Close() }, guestconn.ErrStopped},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				guest, session := newMachine(t).connect(t)
				test.end(guest, session)
				<-guest.Ended()
				synctest.Wait()

				if !errors.Is(guest.Err(), test.want) ||
					session.Send([]byte("{}")) == nil {
					t.Errorf("ended: %v", guest.Err())
				}

				hinted := fmt.Sprint(guest.Err()) == lostSession
				if hinted != errors.Is(test.want, guestconn.ErrLost) {
					t.Errorf("crash hint for %s: %v", name, guest.Err())
				}
			})
		})
	}
}

func TestFailedSignIn(t *testing.T) {
	t.Parallel()

	const late = "no sign-in from the guest within a minute: the VM image may not belong to this afakt, " +
		"the computer may be busy, or the guest's kernel may have crashed (last attempt: "

	for name, test := range map[string]struct {
		act   func(context.Context, *testVM)
		after time.Duration
		want  string
	}{
		"no guest": {func(context.Context, *testVM) {}, time.Minute, late + "none)"},
		"guest that gives up": {
			func(ctx context.Context, machine *testVM) { machine.raw(ctx, "") },
			time.Minute, late + "guest connection lost)",
		},
		"broken protocol": {
			func(ctx context.Context, machine *testVM) {
				machine.raw(ctx, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\xff\xff\xff\x00\x00\x00\x00\x00\x00")
			}, 0,
			"the guest's sign-in failed: guest exceeded a connection limit: frame of 16777215 bytes",
		},
		"ended VM": {
			func(_ context.Context, machine *testVM) { _ = machine.Close() },
			0, "the VM ended before its guest signed in",
		},
		"canceled": {
			func(_ context.Context, machine *testVM) { machine.cancel() },
			0, "stopped waiting for the guest's sign-in: context canceled",
		},
		"another protocol": {
			func(ctx context.Context, machine *testVM) {
				var config tls.Config

				config.MinVersion, config.ServerName = tls.VersionTLS13, "guest"
				config.NextProtos = []string{"\x1b[2J"}
				conn, _ := machine.dial(ctx)
				_ = tls.Client(conn, &config).HandshakeContext(ctx)
			}, 0, refused + `: "guest connection handshake: sign-in refused: TLS: tls: client ` +
				`requested unsupported application protocols ([\"\\x1b[2J\"])"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			failed(t, test.act, test.after, test.want)
		})
	}
}

// failed checks the error of Start, and how long it took.
func failed(
	t *testing.T, act func(context.Context, *testVM), after time.Duration, want string,
) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		machine, began := newMachine(t), time.Now()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		machine.cancel = cancel

		go act(t.Context(), machine)

		_, err := supervisor.Start(ctx, machine, machine.config)

		// Closing the port takes a millisecond.
		took := time.Since(began).Truncate(time.Second)
		if err == nil || err.Error() != want || took != after {
			t.Errorf("after %v: %v", took, err)
		}

		<-machine.gone
	})
}

type failedCase struct {
	change func(*testVM)
	after  time.Duration
	want   string
}

func testFailedCases() map[string]failedCase {
	return map[string]failedCase{
		"no clock": {
			func(machine *testVM) { machine.calls.SyncClock = nil }, 0,
			`the guest's clock isn't set: guest error -32601 "unknown_method": "unknown method"`,
		},
		"canceled clock": {
			func(machine *testVM) {
				machine.calls.SyncClock = hang
				time.AfterFunc(4500*time.Millisecond, machine.cancel)
			}, 4 * time.Second,
			"the guest's clock isn't set: no answer from the guest: context canceled",
		},
		"clock that is late at once": {
			lateClock, time.Second,
			`the guest's clock isn't set: context canceled, after ` +
				`guest error -32005 "late": "try 11"`,
		},
		"silent clock": {
			func(machine *testVM) { machine.calls.SyncClock = hang }, 20 * time.Second,
			"the guest's clock isn't set: the computer may be busy: no answer from the guest: " +
				"context deadline exceeded",
		},
		"always late clock": {
			alwaysLateClock, 20 * time.Second,
			`the guest's clock isn't set: the computer may be busy: context deadline exceeded, ` +
				`after guest error -32005 "late": "try 191"`,
		},
		"refused": {
			func(machine *testVM) {
				machine.create(func() error {
					return errors.New("\x1b[2Jno\u009b disk") //nolint:err113 // any error
				})
			}, 0, notStarted + `guest error -32603 "internal": "\x1b[2Jno\u009b disk"`,
		},
		"canceled create": {func(machine *testVM) {
			machine.calls.ContainerCreate = hang
			time.AfterFunc(time.Second, machine.cancel)
		}, time.Second, notStarted + "no answer from the guest: context canceled"},
		"canceled start": {func(machine *testVM) {
			machine.calls.ContainerStart = hang
			time.AfterFunc(time.Second, machine.cancel)
		}, time.Second, notStarted + "no answer from the guest: context canceled"},
		"slow": {func(machine *testVM) {
			machine.create(func() error {
				time.Sleep(15 * time.Second)

				return nil
			})
			machine.calls.ContainerStart = hang
		}, 20 * time.Second, notStarted + "no answer from the guest: context deadline exceeded"},
		"lost session": {func(machine *testVM) {
			machine.create(func() error { return (<-machine.session).Close() })
		}, 0, notStarted + "guest connection lost"},
	}
}

func TestFailedContainer(t *testing.T) {
	t.Parallel()

	for name, test := range testFailedCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			failed(t, func(ctx context.Context, machine *testVM) {
				test.change(machine)
				machine.boot(ctx)
			}, test.after, test.want)
		})
	}
}

// A person reads which part of the guest's network failed, and nothing that the
// guest wrote.
func TestFailedNetwork(t *testing.T) {
	t.Parallel()

	for reason, want := range map[string]string{
		"network_names":    "the guest refused the names that programs may look up",
		"network_dns":      "the guest's name server did not start",
		"network_resolver": "the guest couldn't write its resolv.conf",
		"network_capture":  "the guest can't capture the connections of programs",
		"network_setup":    "the guest gave no known reason",
	} {
		failed(t, func(ctx context.Context, machine *testVM) {
			machine.create(func() error {
				return &hostconn.CallError{
					Code: guestv1.ErrorCodeInternal, Reason: reason,
					Err: errors.New("nft: /private/path"), //nolint:err113 // any error
				}
			})
			machine.boot(ctx)
		}, 0, notStarted+"set up the network: "+want)
	}
}

const (
	refused    = "the guest and its supervisor refused each other's certificates"
	notStarted = "container did not start: "
)

// lateClock makes the guest say at once that it's late, each time, and cancels.
func lateClock(machine *testVM) {
	tries := 0
	machine.calls.SyncClock = func(context.Context, guestv1.SyncClockParams) (struct{}, error) {
		tries++

		return struct{}{}, &hostconn.CallError{
			Code: guestv1.ErrorCodeDeadlineExceeded, Reason: "late",
			Err: fmt.Errorf("try %d", tries), //nolint:err113 // any error
		}
	}

	time.AfterFunc(1050*time.Millisecond, machine.cancel)
}

// alwaysLateClock makes the guest report late after 5 ms, so the 20 s boot
// deadline always lands inside clockDelay rather than on a boundary.
func alwaysLateClock(machine *testVM) {
	tries := 0
	machine.calls.SyncClock = func(context.Context, guestv1.SyncClockParams) (struct{}, error) {
		time.Sleep(5 * time.Millisecond)

		tries++

		return struct{}{}, &hostconn.CallError{
			Code: guestv1.ErrorCodeDeadlineExceeded, Reason: "late",
			Err: fmt.Errorf("try %d", tries), //nolint:err113 // any error
		}
	}
}

// create makes the guest do work when it creates the container.
func (m *testVM) create(work func() error) {
	done := m.calls.ContainerCreate
	m.calls.ContainerCreate = func(
		ctx context.Context, params guestv1.ContainerCreateParams,
	) (guestv1.ContainerCreateResult, error) {
		result, _ := done(ctx, params)

		return result, work()
	}
}

// Each end refuses the other's certificate at once. On a pipe, the alert and the
// guest's first write would block each other.
func TestRefusedCertificates(t *testing.T) {
	t.Parallel()

	other := newMachine(t).credentials

	for cause, change := range map[string]func(*shared.Guest){
		"TLS: tls: failed to verify certificate": func(g *shared.Guest) {
			g.ClientCertificate, g.ClientKey = other.ClientCertificate, other.ClientKey
		},
		"TLS: remote error: tls: ": func(g *shared.Guest) { g.HostCertificate = other.HostCertificate },
	} {
		t.Run(cause, func(t *testing.T) {
			t.Parallel()

			listener, listenErr := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
			if listenErr != nil {
				panic(listenErr)
			}

			machine, began, failed := newMachine(t), time.Now(), make(chan error, 1)
			change(&machine.credentials)

			ctx, cancel := context.WithCancel(t.Context())

			go func() {
				defer cancel()

				_, err := supervisor.Start(ctx, listener, machine.config)
				failed <- err
			}()

			guest := machine.client(func(ctx context.Context) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", listener.Addr().String())
			})
			_, _ = hostconn.Connect(ctx, guest) // until Start returns

			err := <-failed
			_, port := listener.Accept()

			if err == nil || machine.signed != 0 || !strings.Contains(err.Error(), cause) ||
				!strings.HasPrefix(err.Error(), refused+`: "`) ||
				time.Since(began) > time.Minute/2 || !errors.Is(port, net.ErrClosed) {
				t.Errorf("after %v: %v, port: %v", time.Since(began), err, port)
			}
		})
	}
}

// The guest loses its first connection and the first syncClock, and is too slow
// for the second.
func TestSlowGuest(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine, began, times := newMachine(t), time.Now(), make(chan string, 2)
		machine.flaky, machine.deaf = true, 1
		machine.calls.SyncClock = func(
			ctx context.Context, params guestv1.SyncClockParams,
		) (guestv1.SyncClockResult, error) {
			times <- params.Now

			if len(times) == 1 {
				<-ctx.Done()
			}

			return guestv1.SyncClockResult{}, ctx.Err()
		}

		machine.connect(t)

		<-times

		newest, err := time.Parse(time.RFC3339Nano, <-times)
		// 0.1 s until the next connection, 6 s for the host, 5 s for the guest, and
		// 0.1 s after each of these two.
		took := newest.Sub(began).Truncate(100 * time.Millisecond)
		if err != nil || took != 11300*time.Millisecond {
			t.Errorf("the guest's clock after %v: %v", took, err)
		}
	})
}

func startWithClock(
	t *testing.T, handlerDelay, pauseDelay, createDelay time.Duration,
) (time.Duration, error) {
	t.Helper()

	var (
		took time.Duration
		err  error
	)

	synctest.Test(t, func(t *testing.T) {
		machine, began := newMachine(t), time.Now()
		machine.calls.SyncClock = func(
			ctx context.Context, _ guestv1.SyncClockParams,
		) (guestv1.SyncClockResult, error) {
			select {
			case <-time.After(handlerDelay):
				return guestv1.SyncClockResult{}, nil
			case <-ctx.Done():
				return guestv1.SyncClockResult{}, ctx.Err()
			}
		}

		if createDelay > 0 {
			machine.create(func() error {
				time.Sleep(createDelay)

				return nil
			})
			machine.calls.ContainerStart = hang
		}

		if pauseDelay > 0 {
			signedIn := machine.config.SignedIn
			machine.config.SignedIn = func() {
				signedIn()
				machine.pause(pauseDelay)
			}
		}

		go machine.boot(t.Context())

		guest, startErr := supervisor.Start(t.Context(), machine, machine.config)
		took, err = time.Since(began), startErr

		if guest != nil {
			guest.Close()
		}

		<-machine.gone

		if pauseDelay > 0 {
			time.Sleep(time.Until(*machine.until.Load()))
		}
	})

	return took, err //nolint:wrapcheck // returns Start's error verbatim
}

func checkSlowClockOutcome(
	took time.Duration, err error, wantPrefix string,
	wantAfter time.Duration, fail func(string, ...any),
) {
	if wantPrefix == "" {
		if err != nil {
			fail("after %v: %v", took, err)
		}

		return
	}

	if err == nil || !strings.HasPrefix(err.Error(), wantPrefix) ||
		took.Truncate(time.Second) != wantAfter {
		fail("after %v: %v", took, err)
	}
}

// TestSlowClock checks that syncClock succeeds within the guest's 5 s limit,
// shares the 20 s boot budget with container start, and blames a busy computer
// when every attempt exceeds the guest or host limit.
func TestSlowClock(t *testing.T) {
	t.Parallel()

	const busy = "the guest's clock isn't set: the computer may be busy:"

	for _, test := range []struct {
		name                             string
		handlerDelay, pauseDelay, create time.Duration
		wantPrefix                       string
		wantAfter                        time.Duration
	}{
		{"2s handler starts", 2 * time.Second, 0, 0, "", 0},
		{"5.1s pre-read pause starts", 0, 5100 * time.Millisecond, 0, "", 0},
		{"shared container budget", 4 * time.Second, 0, 15 * time.Second, notStarted, 20 * time.Second},
		{"pre-read pause over host wait fails", 0, 21 * time.Second, 0, busy, 20 * time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			took, err := startWithClock(t, test.handlerDelay, test.pauseDelay, test.create)
			checkSlowClockOutcome(took, err, test.wantPrefix, test.wantAfter, t.Fatalf)
		})
	}

	t.Run("generated handler delays", func(t *testing.T) {
		t.Parallel()

		rapid.Check(t, func(run *rapid.T) {
			wantPrefix := ""
			delay := time.Duration(rapid.IntRange(1100, 4900).Draw(run, "ok")) * time.Millisecond

			if !rapid.Bool().Draw(run, "succeeds") {
				wantPrefix = busy
				ms := rapid.IntRange(5100, 6500).Draw(run, "slow")
				delay = time.Duration(ms) * time.Millisecond
			}

			took, err := startWithClock(t, delay, 0, 0)
			checkSlowClockOutcome(took, err, wantPrefix, 20*time.Second, run.Fatalf)
		})
	})
}

// The session gets lost while the exit code is delivered. That counts as its end
// only after the delivery.
func TestMainProcess(t *testing.T) {
	t.Parallel()

	for ending, test := range map[string]struct {
		codes []int
		want  string
	}{
		`"exited","code":7`: {[]int{7}, lostSession},
		`"lost"`:            {nil, "the guest lost track of the workload's main process"},
	} {
		t.Run(ending, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine, closed := newMachine(t), make(chan struct{})
				exited := machine.config.Exited
				machine.config.Exited = func(code int) { <-closed; exited(code) }
				guest, session := machine.connect(t)

				sent := session.Send([]byte(`{"jsonrpc":"2.0","method":"container.exited",` +
					`"params":{"name":"main","finished_at_ms":1,"request_id":"` +
					<-machine.started + `","reason":` + ending + `}}`))
				// By now, the code is being delivered.
				lost := isOver(guest)
				_ = session.Close()

				close(closed)
				<-guest.Ended()

				if sent != nil || lost != (test.codes == nil) || guest.Err().Error() != test.want ||
					!slices.Equal(machine.codes, test.codes) {
					t.Errorf("sent: %v, codes: %v, ended: %v", sent, machine.codes, guest.Err())
				}
			})
		})
	}
}

func TestOnAttach(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := newMachine(t)
		machine.config.OnAttach = func() bool { return true }
		guest, _ := machine.connect(t)

		time.Sleep(time.Hour)

		if len(machine.started) != 0 || isOver(guest) {
			t.Error("the main process started, or the guest ended:", guest.Err())
		}
	})
}
