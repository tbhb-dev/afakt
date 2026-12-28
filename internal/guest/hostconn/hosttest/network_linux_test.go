// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/agent"
	"go.tbhb.dev/afakt/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

// Setups of the network that don't fail with a reason of their own.
const works, panics, unclassified = "", "panic", "network_setup"

// setup returns what a setup of the network with this outcome returns.
func setup(outcome string) error {
	err := errors.New("broken") //nolint:err113 // Any error.

	switch outcome {
	case works:
		return nil
	case panics:
		panic(err)
	case unclassified:
		return err // It has no reason of its own.
	default:
		return &hostconn.CallError{Code: guestv1.ErrorCodeInternal, Reason: outcome, Err: err}
	}
}

// createAll makes several calls of container.create at once, and one after them.
// It returns what happened in the guest, in order, and the answers.
func createAll(t *testing.T, names *[]string, calls int, outcome string) ([]string, []string) {
	t.Helper()

	var events []string

	closed := make(chan struct{})
	listener := &memory{make(chan net.Conn), closed, sync.OnceFunc(func() { close(closed) })}
	dial := func(context.Context) (net.Conn, error) {
		near, far := net.Pipe()
		listener.conns <- far

		return near, nil
	}
	guest := signInOver(t, listener, dial, func(config *agent.Config, _ *guestconn.Config) {
		config.Network = func(_ context.Context, got []string, _ capture.DialFunc) error {
			events = append(events, fmt.Sprint("network ", got))

			// Time for the other calls to come. They wait for a mutex, and while
			// they do, no sleep ends in a bubble.
			for range 1000 {
				runtime.Gosched()
			}

			events = append(events, "done")

			return setup(outcome)
		}
	})
	guest.created = func() { events = append(events, "container") }
	answers := make([]string, calls+1)

	var running sync.WaitGroup
	for call := range calls {
		running.Go(func() { answers[call] = guest.create(t, names) })
	}

	running.Wait()

	answers[calls] = guest.create(t, names)

	return events, answers
}

// However many calls make the container, the network is set up once, with the
// names of the request, and before the container. If that fails, there's no
// container, and each call gets the same reason.
func TestNetworkFirst(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		names := rapid.SampledFrom([]*[]string{nil, {}, {"b.test", "a.test"}}).Draw(run, "names")
		calls := rapid.IntRange(1, 16).Draw(run, "calls")
		outcome := rapid.SampledFrom([]string{
			works, panics, "network_names", "network_dns", "network_resolver", "network_capture",
			unclassified,
		}).Draw(run, "outcome")

		var events, answers []string

		synctest.Test(t, func(t *testing.T) {
			events, answers = createAll(t, names, calls, outcome)
		})

		want, reason := []string{"network []", "done"}, outcome
		if names != nil {
			want[0] = fmt.Sprint("network ", *names)
		}

		switch outcome {
		case works:
			want, reason = append(want, "container"), "<nil>"
		case panics:
			reason = unclassified
		}

		if !slices.Equal(events, want) {
			run.Errorf("the guest did %q", events)
		}

		for _, answer := range answers {
			// Only the first call hears of the panic itself.
			if !strings.Contains(answer, reason) && !strings.Contains(answer, "panicked") {
				run.Errorf("%s in place of %s", answer, reason)
			}
		}
	})
}

// network is what the agent gave the setup of the network.
type network struct {
	ctx  context.Context //nolint:containedctx // What the test looks at.
	dial capture.DialFunc
}

// captured signs in a guest whose programs connect to the returned address. The
// other side sends back what it gets, and the host refuses down.test.
func captured(t *testing.T) (*machine, network, string) {
	t.Helper()

	given, programs, destination := make(chan network, 1), loopback(t), loopback(t)
	guest := signIn(t, func(config *agent.Config, host *guestconn.Config) {
		host.Dial = dialFunc(
			func(_ context.Context, name string, _ uint16) (guestconn.Conn, error) {
				if name == "down.test" {
					return nil, net.ErrClosed
				}

				//nolint:errcheck,forcetypeassert // TCP listener
				return net.DialTCP("tcp4", nil, destination.Addr().(*net.TCPAddr))
			},
		)
		config.Network = func(ctx context.Context, _ []string, dial capture.DialFunc) error {
			given <- network{ctx, dial}

			go capture.Serve(ctx, programs, oneName{}, dial)

			return nil
		}
	})

	go func() {
		conn, err := destination.Accept()
		if err == nil {
			_, _ = io.Copy(conn, conn)
		}
	}()

	_ = guest.create(t, nil) // The call is over now.

	return guest, <-given, programs.Addr().String()
}

// echo sends the greeting, and returns what comes back.
func echo(t *testing.T, conn net.Conn) string {
	t.Helper()

	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	_, _ = io.WriteString(conn, greeting)
	got := make([]byte, len(greeting))
	count, _ := io.ReadFull(conn, got)

	return string(got[:count])
}

// After a refusal by the host, the capture gets a plain nil in place of a
// connection.
func TestNetworkRefusal(t *testing.T) {
	t.Parallel()

	_, network, _ := captured(t)

	conn, err := network.dial(t.Context(), "down.test", 443)
	if conn != nil || err == nil {
		t.Errorf("got %v: %v", conn, err)
	}
}

// The network goes on after the call that started it, and ends with Run. An open
// connection holds up neither the save nor the end of Run.
func TestNetworkLasts(t *testing.T) {
	t.Parallel()

	guest, network, address := captured(t)

	program, err := new(net.Dialer).DialContext(t.Context(), "tcp", address)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	defer func() { _ = program.Close() }()

	if got := echo(t, program); got != greeting || network.ctx.Err() != nil {
		t.Fatalf("got %q, network: %v", got, network.ctx.Err())
	}

	begun := time.Now()
	saved := guest.ask(t, "shutdown", struct{}{})
	ended := <-guest.ran

	if took := time.Since(begun); saved != "map[saved:[workspace]] <nil>" || ended != nil ||
		took > 5*time.Second {
		t.Errorf("%s, %v after %v", saved, ended, took)
	}

	if got := echo(t, program); got != "" || network.ctx.Err() == nil {
		t.Errorf("after Run: got %q, network: %v", got, network.ctx.Err())
	}
}
