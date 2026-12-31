// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// A proxy that breaks its API is this test program under another name. The name says how it breaks it, because the
// supervisor gives its proxy no variables and no arguments.
const brokenProxy = "broken-proxy-"

const afterStart = "after-start-"

// brokenLines are lines that no proxy may send.
var brokenLines = map[string]string{
	"unknown":   `{"type":"run","command":"sh"}` + "\n",
	"oversized": `{"type":"outputGap"` + strings.Repeat(" ", 1<<17) + "}\n",
	"cut":       `{"type":"exited","code":0`,
}

// brokenAnswers are answers to a health order that no proxy may give.
var brokenAnswers = map[string]struct {
	status int
	body   string
}{
	"health-unknown":   {http.StatusOK, `{"uptimeMs":1,"containerdReady":true,"path":"/etc"}`},
	"health-oversized": {http.StatusOK, strings.Repeat(" ", maxAnswer+1)},
	"health-status":    {http.StatusTeapot, `{}`},
	"health-refusal":   {http.StatusBadGateway, `{"kind":"run","reason":"","message":""}`},
}

// serveBroken is the broken proxy: it reports a sign-in and takes the create and start orders, and then breaks its
// API in the way that its name says.
func serveBroken(how string) error {
	_, err := handover.Decode(os.Stdin)
	if err != nil {
		return err
	}

	conn, err := sockets.Inherited(handover.ControlDescriptor, "supervisor")
	if err != nil {
		return err
	}

	certificate, err := os.ReadFile(filepath.Join(filepath.Dir(os.Args[0]), "authority.pem"))
	if err != nil {
		return err
	}

	signedIn, err := json.Marshal(map[string]string{"type": "signedIn", "certificate": string(certificate)})
	if err != nil {
		return err
	}

	started, gone := make(chan struct{}), make(chan struct{})

	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/messages":
			if line, early := brokenLines[how]; early {
				_, _ = io.WriteString(writer, line)

				return
			}

			_, _ = writer.Write(append(signedIn, '\n'))
			_ = http.NewResponseController(writer).Flush()

			<-started

			if line, late := brokenLines[strings.TrimPrefix(how, afterStart)]; late {
				_, _ = io.WriteString(writer, line)

				return
			}

			<-request.Context().Done()
		case "/v1/container":
			if how == "refuses" {
				writer.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(writer,
					`{"kind":"invalid","reason":"bad\nreason","message":"\u001b[31mwords"}`)

				return
			}

			writer.WriteHeader(http.StatusNoContent)
		case "/v1/container/start":
			writer.WriteHeader(http.StatusNoContent)
			close(started)
		case "/v1/health":
			broken := brokenAnswers[how]
			writer.WriteHeader(broken.status)
			_, _ = io.WriteString(writer, broken.body)
		}
	})

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	server := new(http.Server)
	server.Handler, server.Protocols = handler, &protocols
	server.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			close(gone)
		}
	}

	one := make(chan net.Conn, 1)
	one <- conn

	go func() { _ = server.Serve(&listener{one: one, gone: gone}) }()

	<-gone // The supervisor kills the proxy before that, and it must.

	return nil
}

type listener struct {
	one  chan net.Conn
	gone chan struct{}
}

func (l *listener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.one:
		return conn, nil
	case <-l.gone:
		return nil, net.ErrClosed
	}
}

func (*listener) Close() error   { return nil }
func (*listener) Addr() net.Addr { return &net.UnixAddr{Name: "supervisor", Net: "unix"} }

func newBrokenWorld(t *testing.T, how string) (context.Context, *world) {
	t.Helper()

	return newWorld(t, func(t *testing.T, dir string) string {
		t.Helper()

		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}

		authority := pem.EncodeToMemory(&pem.Block{
			Type:  "CERTIFICATE",
			Bytes: certificate(t, "authority.test", 0).Certificate[0],
		})

		err = os.WriteFile(filepath.Join(dir, "authority.pem"), authority, 0o600)
		if err != nil {
			t.Fatal(err)
		}

		path := filepath.Join(dir, brokenProxy+how)

		err = os.Symlink(self, path)
		if err != nil {
			t.Fatal(err)
		}

		return path
	})
}

// Safety: a message outside the set, over its limit, or cut off, ends the instance: before the sign-in, the start
// fails. Later, the session ends with that, and reports no exit from it.
func TestABadMessageEndsTheInstance(t *testing.T) {
	t.Parallel()

	want := map[string]error{"unknown": errUnknown, "oversized": errOversized, "cut": errCut}

	for how, broken := range want {
		t.Run(how+" before the sign-in", func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newBrokenWorld(t, how)

			session, err := fixture.supervisor.Supervise(ctx, fixture.start(ctx, http.StatusOK))
			if session != nil || !errors.Is(err, broken) || ctx.Err() != nil {
				t.Fatalf("got %v", err)
			}
		})

		t.Run(how+" after the start", func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newBrokenWorld(t, afterStart+how)
			start := fixture.start(ctx, http.StatusOK)
			start.Exited = func(int) { t.Error("an exit was reported") }

			session, err := fixture.supervisor.Supervise(ctx, start)
			if err != nil || session == nil {
				t.Fatal(err)

				return
			}

			t.Cleanup(session.Close)
			receive(ctx, t, session.Ended())

			if !errors.Is(session.Err(), broken) || ctx.Err() != nil {
				t.Fatalf("the session ended with %v", session.Err())
			}
		})
	}
}

// Safety: an answer to an order that isn't one of the proxy's ends the instance too.
func TestABadAnswerEndsTheInstance(t *testing.T) {
	t.Parallel()

	for how := range brokenAnswers {
		t.Run(how, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newBrokenWorld(t, how)

			session, err := fixture.supervisor.Supervise(ctx, fixture.start(ctx, http.StatusOK))
			if err != nil || session == nil {
				t.Fatal(err)

				return
			}

			t.Cleanup(session.Close)

			_, err = session.Health(ctx, guestv1.HealthParams{UnderscoreMeta: nil})
			if !errors.Is(err, control.ErrSessionEnded) {
				t.Errorf("the order got %v", err)
			}

			receive(ctx, t, session.Ended())

			if !errors.Is(session.Err(), errProxy) || ctx.Err() != nil {
				t.Fatalf("the session ended with %v", session.Err())
			}
		})
	}
}

// Safety: the guest's words in a refused order are escaped where they're shown.
func TestARefusedCreateQuotesTheGuest(t *testing.T) {
	t.Parallel()

	ctx, fixture := newBrokenWorld(t, "refuses")

	_, err := fixture.supervisor.Supervise(ctx, fixture.start(ctx, http.StatusOK))
	if err == nil || !strings.Contains(err.Error(), `\x1b[31mwords`) ||
		strings.ContainsAny(err.Error(), "\x1b\n") {
		t.Errorf("got %q", err)
	}
}

// Safety: the record that the container was created is written before it starts, and a stop between the two still
// wins.
func TestAStopBetweenCreateAndStartWins(t *testing.T) {
	t.Parallel()

	for _, stopped := range []bool{false, true} {
		ctx, fixture := newWorld(t, realProxy)
		start := fixture.start(ctx, http.StatusOK)

		var called []string

		note := func(name string) func() { return func() { called = append(called, name) } }
		start.SignedIn, start.Ran = note("signed in"), note("ran")
		start.Created = func() error {
			note("created " + strconv.Itoa(len(fixture.guest.started)))()

			return nil
		}
		start.OnAttach = func() bool {
			note("attached " + strconv.Itoa(len(fixture.guest.started)))()

			return !stopped
		}

		session, err := fixture.supervisor.Supervise(ctx, start)
		if session != nil {
			t.Cleanup(session.Close)
		}

		want := []string{"signed in", "created 0", "attached 0", "ran"}
		starts := 1

		if stopped {
			want, starts = want[:3], 0
		}

		if stopped != errors.Is(err, errStopped) || !slices.Equal(called, want) ||
			len(fixture.guest.started) != starts {
			t.Errorf("stopped %t: %v, %q, and %d starts", stopped, err, called, len(fixture.guest.started))
		}
	}
}
