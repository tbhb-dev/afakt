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
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/adapter/supervisor/supervisortest"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// testVM is a VM with a guest, in memory.
type testVM = supervisortest.Machine

// hang answers only once nobody waits anymore.
//
//nolint:ireturn,unparam // the signature of a call
func hang[P, R any](ctx context.Context, _ P) (R, error) {
	var none R

	<-ctx.Done()

	return none, context.Canceled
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
		machine := supervisortest.New(t)
		spare, accepted := net.Pipe()

		go func() { machine.Conns <- accepted }()

		synctest.Wait() // so that Start accepts it before the guest's own connection

		guest, session := machine.Connect(t)
		_, late := machine.Dial(t.Context())

		// Another guest with this boot's certificates, and a newer number.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, second := hostconn.Connect(ctx, machine.Client(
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

// Without a Dial, and with one that refuses, the guest gets the same status and
// no reason, however often it asks. The session goes on.
func TestTunnelsRefused(t *testing.T) {
	t.Parallel()

	for name, dial := range map[string]guestconn.Dialer{
		"no Dial": nil,
		"denied": supervisortest.DialFunc(func(context.Context, string, uint16) (guestconn.Conn, error) {
			return nil, new(egress.Policy).Check(netip.MustParseAddrPort("10.0.0.1:443"))
		}),
	} {
		synctest.Test(t, func(t *testing.T) {
			machine := supervisortest.New(t)
			machine.Config.Dial = dial
			guest, session := machine.Connect(t)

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
		machine, asked := supervisortest.New(t), make(chan string, 1)
		machine.Config.Dial = supervisortest.DialFunc(func(
			_ context.Context, name string, port uint16,
		) (guestconn.Conn, error) {
			asked <- fmt.Sprint(name, " ", port)

			return supervisortest.Upstream{Conn: near}, nil
		})
		guest, session := machine.Connect(t)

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
				guest, session := supervisortest.New(t).Connect(t)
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
			func(ctx context.Context, machine *testVM) { machine.Raw(ctx, "") },
			time.Minute, late + "guest connection lost)",
		},
		"broken protocol": {
			func(ctx context.Context, machine *testVM) {
				machine.Raw(ctx, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\xff\xff\xff\x00\x00\x00\x00\x00\x00")
			}, 0,
			"the guest's sign-in failed: guest exceeded a connection limit: frame of 16777215 bytes",
		},
		"ended VM": {
			func(_ context.Context, machine *testVM) { _ = machine.Close() },
			0, "the VM ended before its guest signed in",
		},
		"canceled": {
			func(_ context.Context, machine *testVM) { machine.Cancel() },
			0, "stopped waiting for the guest's sign-in: context canceled",
		},
		"another protocol": {
			func(ctx context.Context, machine *testVM) {
				var config tls.Config

				config.MinVersion, config.ServerName = tls.VersionTLS13, "guest"
				config.NextProtos = []string{"\x1b[2J"}
				conn, _ := machine.Dial(ctx)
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
		machine, began := supervisortest.New(t), time.Now()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		machine.Cancel = cancel

		go act(t.Context(), machine)

		_, err := supervisor.Start(ctx, machine, machine.Config)

		// Closing the port takes a millisecond.
		took := time.Since(began).Truncate(time.Second)
		if err == nil || err.Error() != want || took != after {
			t.Errorf("after %v: %v", took, err)
		}

		<-machine.Gone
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
			func(machine *testVM) { machine.Calls.SyncClock = nil }, 0,
			`the guest's clock isn't set: guest error -32601 "unknown_method": "unknown method"`,
		},
		"canceled clock": {
			func(machine *testVM) {
				machine.Calls.SyncClock = hang
				time.AfterFunc(4500*time.Millisecond, machine.Cancel)
			}, 4 * time.Second,
			"the guest's clock isn't set: no answer from the guest: context canceled",
		},
		"clock that is late at once": {
			lateClock, time.Second,
			`the guest's clock isn't set: context canceled, after ` +
				`guest error -32005 "late": "try 11"`,
		},
		"silent clock": {
			func(machine *testVM) { machine.Calls.SyncClock = hang }, 20 * time.Second,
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
				machine.Create(func() error {
					return errors.New("\x1b[2Jno\u009b disk") //nolint:err113 // any error
				})
			}, 0, notStarted + `guest error -32603 "internal": "\x1b[2Jno\u009b disk"`,
		},
		"canceled create": {func(machine *testVM) {
			machine.Calls.ContainerCreate = hang
			time.AfterFunc(time.Second, machine.Cancel)
		}, time.Second, notStarted + "no answer from the guest: context canceled"},
		"canceled start": {func(machine *testVM) {
			machine.Calls.ContainerStart = hang
			time.AfterFunc(time.Second, machine.Cancel)
		}, time.Second, notStarted + "no answer from the guest: context canceled"},
		"slow": {func(machine *testVM) {
			machine.Create(func() error {
				time.Sleep(15 * time.Second)

				return nil
			})
			machine.Calls.ContainerStart = hang
		}, 20 * time.Second, notStarted + "no answer from the guest: context deadline exceeded"},
		"lost session": {func(machine *testVM) {
			machine.Create(func() error { return (<-machine.Session).Close() })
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
				machine.Boot(ctx)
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
			machine.Create(func() error {
				return &hostconn.CallError{
					Code: guestv1.ErrorCodeInternal, Reason: reason,
					Err: errors.New("nft: /private/path"), //nolint:err113 // any error
				}
			})
			machine.Boot(ctx)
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
	machine.Calls.SyncClock = func(context.Context, guestv1.SyncClockParams) (struct{}, error) {
		tries++

		return struct{}{}, &hostconn.CallError{
			Code: guestv1.ErrorCodeDeadlineExceeded, Reason: "late",
			Err: fmt.Errorf("try %d", tries), //nolint:err113 // any error
		}
	}

	time.AfterFunc(1050*time.Millisecond, machine.Cancel)
}

// alwaysLateClock makes the guest report late after 5 ms, so the 20 s boot
// deadline always lands inside clockDelay rather than on a boundary.
func alwaysLateClock(machine *testVM) {
	tries := 0
	machine.Calls.SyncClock = func(context.Context, guestv1.SyncClockParams) (struct{}, error) {
		time.Sleep(5 * time.Millisecond)

		tries++

		return struct{}{}, &hostconn.CallError{
			Code: guestv1.ErrorCodeDeadlineExceeded, Reason: "late",
			Err: fmt.Errorf("try %d", tries), //nolint:err113 // any error
		}
	}
}

// Each end refuses the other's certificate at once. On a pipe, the alert and the
// guest's first write would block each other.
func TestRefusedCertificates(t *testing.T) {
	t.Parallel()

	other := supervisortest.New(t).Credentials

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

			machine, began, failed := supervisortest.New(t), time.Now(), make(chan error, 1)
			change(&machine.Credentials)

			ctx, cancel := context.WithCancel(t.Context())

			go func() {
				defer cancel()

				_, err := supervisor.Start(ctx, listener, machine.Config)
				failed <- err
			}()

			guest := machine.Client(func(ctx context.Context) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", listener.Addr().String())
			})
			_, _ = hostconn.Connect(ctx, guest) // until Start returns

			err := <-failed
			_, port := listener.Accept()

			if err == nil || machine.Signed != 0 || !strings.Contains(err.Error(), cause) ||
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
		machine, began, times := supervisortest.New(t), time.Now(), make(chan string, 2)
		machine.Flaky, machine.Deaf = true, 1
		machine.Calls.SyncClock = func(
			ctx context.Context, params guestv1.SyncClockParams,
		) (guestv1.SyncClockResult, error) {
			times <- params.Now

			if len(times) == 1 {
				<-ctx.Done()
			}

			return guestv1.SyncClockResult{}, ctx.Err()
		}

		machine.Connect(t)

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
		machine, began := supervisortest.New(t), time.Now()
		machine.Calls.SyncClock = func(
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
			machine.Create(func() error {
				time.Sleep(createDelay)

				return nil
			})
			machine.Calls.ContainerStart = hang
		}

		if pauseDelay > 0 {
			signedIn := machine.Config.SignedIn
			machine.Config.SignedIn = func() {
				signedIn()
				machine.Pause(pauseDelay)
			}
		}

		go machine.Boot(t.Context())

		guest, startErr := supervisor.Start(t.Context(), machine, machine.Config)
		took, err = time.Since(began), startErr

		if guest != nil {
			guest.Close()
		}

		<-machine.Gone

		if pauseDelay > 0 {
			time.Sleep(time.Until(*machine.Until.Load()))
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
				machine, closed := supervisortest.New(t), make(chan struct{})
				exited := machine.Config.Exited
				machine.Config.Exited = func(code int) { <-closed; exited(code) }
				guest, session := machine.Connect(t)

				sent := session.Send([]byte(`{"jsonrpc":"2.0","method":"container.exited",` +
					`"params":{"name":"main","finished_at_ms":1,"request_id":"` +
					<-machine.Started + `","reason":` + ending + `}}`))
				// By now, the code is being delivered.
				lost := isOver(guest)
				_ = session.Close()

				close(closed)
				<-guest.Ended()

				if sent != nil || lost != (test.codes == nil) || guest.Err().Error() != test.want ||
					!slices.Equal(machine.Codes, test.codes) {
					t.Errorf("sent: %v, codes: %v, ended: %v", sent, machine.Codes, guest.Err())
				}
			})
		})
	}
}

func TestOnAttach(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := supervisortest.New(t)
		machine.Config.OnAttach = func() bool { return true }
		guest, _ := machine.Connect(t)

		time.Sleep(time.Hour)

		if len(machine.Started) != 0 || isOver(guest) {
			t.Error("the main process started, or the guest ended:", guest.Err())
		}
	})
}
