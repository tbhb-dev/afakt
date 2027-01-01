// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyinherit"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// A proxy that breaks its API is this test program under another name. The name says how it breaks it, because the
// supervisor gives its proxy no variables and no arguments.
const brokenProxy = "broken-proxy-"

const afterStart = "after-start-"

// asks is the proxy that asks for a socket after the start, and goes on.
const asks = "asks"

// brokenLines are lines that no proxy may send.
func brokenLines() map[string]string {
	return map[string]string{
		"unknown":   `{"type":"run","command":"sh"}` + "\n",
		"oversized": `{"type":"outputGap"` + strings.Repeat(" ", 1<<17) + "}\n",
		"cut":       `{"type":"exited","code":0`,
	}
}

type brokenAnswer struct {
	status int
	body   string
}

// brokenAnswers are answers to a health order that no proxy may give.
func brokenAnswers() map[string]brokenAnswer {
	return map[string]brokenAnswer{
		"health-unknown":   {http.StatusOK, `{"uptimeMs":1,"containerdReady":true,"path":"/etc"}`},
		"health-oversized": {http.StatusOK, strings.Repeat(" ", maxAnswer+1)},
		"health-status":    {http.StatusTeapot, `{}`},
		"health-refusal":   {http.StatusBadGateway, `{"kind":"run","reason":"","message":""}`},
		"health-empty":     {http.StatusOK, `{}`},
		"health-null":      {http.StatusOK, `{"uptimeMs":1,"containerdReady":null}`},
		"health-half":      {http.StatusOK, `{"containerdReady":true}`},
		"health-no-reason": {http.StatusBadGateway, `{"kind":"internal","message":""}`},
	}
}

// endings are what a proxy says after the start, and whether its messages end there.
func endings() map[string]struct {
	lines string
	over  bool
} {
	const (
		exited    = `{"type":"exited","code":3}` + "\n"
		outputEnd = `{"type":"outputEnd"}` + "\n"
		lost      = `{"type":"disconnected"}` + "\n"
		noisy     = `{"type":"outputGap"}` + "\n" + `{"type":"outputEnd","problem":"again"}` + "\n"
	)

	return map[string]struct {
		lines string
		over  bool
	}{
		"drops":            {lost, false},
		"violates":         {`{"type":"disconnected","problem":"\u001b[31mbad"}` + "\n", false},
		"exits-then-drops": {exited + outputEnd + lost, false},
		"ends":             {"", true},
		"repeats":          {strings.Repeat(noisy, 20000) + lost, false},
		"exits-twice":      {exited + exited, false},
		"never-signed-in":  {`{"type":"disconnected","problem":"no guest"}` + "\n", false},
		asks:               {`{"type":"connect"}` + "\n", false},
	}
}

// floodBytes is more of the proxy's own lines than the supervisor's log keeps.
const floodBytes = keptLog + 1<<20

// broken is the API of a proxy that reports a sign-in and takes the create and start orders, and then breaks its API in
// the way that how says.
type broken struct {
	how      string
	signedIn []byte
	started  chan struct{}
}

func (b broken) messages(writer http.ResponseWriter, request *http.Request) {
	line, early := brokenLines()[b.how]
	if early {
		_, _ = io.WriteString(writer, line)

		return
	}

	said := endings()[b.how]
	if b.how == "never-signed-in" {
		_, _ = io.WriteString(writer, said.lines)
		_ = http.NewResponseController(writer).Flush()

		<-request.Context().Done()

		return
	}

	_, _ = writer.Write(append(b.signedIn, '\n'))
	_ = http.NewResponseController(writer).Flush()

	<-b.started

	line, late := brokenLines()[strings.TrimPrefix(b.how, afterStart)]
	if late {
		_, _ = io.WriteString(writer, line)

		return
	}

	_, _ = io.WriteString(writer, said.lines)
	_ = http.NewResponseController(writer).Flush()

	if !said.over {
		<-request.Context().Done()
	}
}

func (broken) save(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(writer, `{"workspace":true}`)
}

func (b broken) create(writer http.ResponseWriter, _ *http.Request) {
	if b.how == "refuses" {
		writer.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(writer,
			`{"kind":"invalid","reason":"bad\nreason","message":"\u001b[31mwords"}`)

		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func (b broken) start(writer http.ResponseWriter, _ *http.Request) {
	if b.how == "floods-log" {
		// The answer waits until the supervisor has read it all.
		line := []byte(strings.Repeat("flood ", 1<<10) + "\n")
		for written := 0; written < floodBytes; written += len(line) {
			_, _ = os.Stderr.Write(line)
		}
	}

	writer.WriteHeader(http.StatusNoContent)
	close(b.started)
}

func (b broken) health(writer http.ResponseWriter, request *http.Request) {
	if b.how == "health-hangs" {
		<-request.Context().Done()

		return
	}

	answer := brokenAnswers()[b.how]
	writer.WriteHeader(answer.status)
	_, _ = io.WriteString(writer, answer.body)
}

// signedInLine is the sign-in of a broken proxy, with the authority that the test left beside it.
func signedInLine() ([]byte, error) {
	dir, err := os.OpenRoot(filepath.Dir(os.Args[0]))
	if err != nil {
		return nil, fmt.Errorf("open the proxy fixture directory: %w", err)
	}

	defer func() { _ = dir.Close() }()

	authority, err := dir.ReadFile("authority.pem")
	if err != nil {
		return nil, err
	}

	line, err := json.Marshal(
		map[string]string{"type": "signedIn", "certificate": string(authority)},
	)
	if err != nil {
		return nil, fmt.Errorf("encode the sign-in: %w", err)
	}

	return line, nil
}

// noSandbox is a proxy whose system refuses the sandbox.
const noSandbox = "no-sandbox"

var errFixtureSandbox = errors.New("shut the workload proxy in: the stand-in's system refuses")

// serveBroken is the broken proxy.
func serveBroken(how string) error {
	handed := handover.NewReader(os.Stdin)

	document, err := handed.Document()
	if err != nil {
		return err
	}

	if how == noSandbox {
		return errFixtureSandbox
	}

	_, err = os.Stdout.WriteString(handover.Ready)
	if err != nil {
		return err
	}

	_, err = handed.Values()
	if err != nil {
		return err
	}

	// The guest's connections stay unread, so no guest of this proxy signs in by itself.
	_, conn, _, err := proxyinherit.Inherit(document.Inherited)
	if err != nil {
		return err
	}

	signedIn, err := signedInLine()
	if err != nil {
		return err
	}

	api := broken{how: how, signedIn: signedIn, started: make(chan struct{})}

	routes := http.NewServeMux()
	routes.HandleFunc("/v1/messages", api.messages)
	routes.HandleFunc("/v1/container", api.create)
	routes.HandleFunc("/v1/container/start", api.start)
	routes.HandleFunc("/v1/health", api.health)
	routes.HandleFunc("/v1/save", api.save)
	// Each boot gets the server, and this proxy takes it and does nothing with it.
	routes.HandleFunc("/v1/access", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})

	serveOneUntilGone(conn, routes)

	return nil
}

// serveOneUntilGone serves routes on conn until the supervisor closes it, or kills the proxy.
func serveOneUntilGone(conn net.Conn, routes http.Handler) {
	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	gone := make(chan struct{})

	server := new(http.Server)
	server.Handler, server.Protocols = routes, &protocols
	server.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			close(gone)
		}
	}

	one := make(chan net.Conn, 1)
	one <- conn

	go func() { _ = server.Serve(&listener{one: one, gone: gone}) }()

	<-gone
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
			Type: certificatePEM, Headers: nil,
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

			session, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
			if session != nil || !errors.Is(err, broken) || ctx.Err() != nil {
				t.Fatalf("got %v", err)
			}
		})

		t.Run(how+" after the start", func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newBrokenWorld(t, afterStart+how)
			instance := fixture.instance(ctx, http.StatusOK)
			instance.Exited = func(int) { t.Error("an exit was reported") }

			session, err := fixture.supervisor.Supervise(ctx, instance)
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

	for how := range brokenAnswers() {
		t.Run(how, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newBrokenWorld(t, how)

			session, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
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

// silentProxy is the supervisor's end of a proxy that takes each request and never starts an answer.
func silentProxy(ctx context.Context, t *testing.T) *orders {
	t.Helper()

	near, proxy := net.Pipe()

	silent := http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	})

	var serving sync.WaitGroup

	serving.Go(func() { serveOneUntilGone(proxy, silent) })

	opened, err := openOrders(ctx, near)
	if err != nil || opened == nil {
		panic(err)
	}

	t.Cleanup(func() {
		opened.close()

		_ = near.Close()

		serving.Wait()
	})

	return opened
}

// Liveness: a proxy that never starts its answer doesn't hold the boot past the sign-in's limit.
func TestAProxyThatNeverAnswersDoesNotHoldTheBoot(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), testLimit)
	t.Cleanup(cancel)

	_, _, err := signedIn(ctx, silentProxy(ctx, t), time.After(100*time.Millisecond))
	if !errors.Is(err, errSilent) || !errors.Is(err, errSignedIn) || ctx.Err() != nil {
		t.Fatalf("got %v", err)
	}
}

// Safety: a save without its field ends the instance, and doesn't count as a disk that wasn't saved.
func TestASaveWithoutItsFieldIsRefused(t *testing.T) {
	t.Parallel()

	for _, body := range []string{`{}`, `{"workspace":null}`, `null`} {
		orders := &orders{conn: nil, client: nil, broken: make(chan error, 1)}

		err := orders.judge(http.StatusOK, []byte(body), new(api.Saved))
		if !errors.Is(err, control.ErrSessionEnded) || !errors.Is(err, errProxy) {
			t.Errorf("%s: got %v", body, err)
		}
	}
}

// Liveness: an order that the proxy never answers ends at the supervisor's own limit, and the session goes on.
func TestAnOrderWithoutAnAnswerEnds(t *testing.T) {
	t.Parallel()

	ctx, fixture := newBrokenWorld(t, "health-hangs")

	session, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
	if err != nil || session == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(session.Close)

	_, err = session.Health(ctx, guestv1.HealthParams{UnderscoreMeta: nil})
	if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil || session.Err() != nil {
		t.Errorf("the order got %v", err)
	}
}

// Safety: the guest's words in a refused order are escaped where they're shown.
func TestARefusedCreateQuotesTheGuest(t *testing.T) {
	t.Parallel()

	ctx, fixture := newBrokenWorld(t, "refuses")

	_, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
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
		instance := fixture.instance(ctx, http.StatusOK)

		var called []string

		note := func(name string) func() { return func() { called = append(called, name) } }
		instance.SignedIn, instance.Ran = note("signed in"), note("ran")
		instance.Created = func() error {
			note("created " + strconv.Itoa(len(fixture.guest.started)))()

			return nil
		}
		instance.OnAttach = func() bool {
			note("attached " + strconv.Itoa(len(fixture.guest.started)))()

			return !stopped
		}

		session, err := fixture.supervisor.Supervise(ctx, instance)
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
			t.Errorf(
				"stopped %t: %v, %q, and %d starts",
				stopped,
				err,
				called,
				len(fixture.guest.started),
			)
		}
	}
}
