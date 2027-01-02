// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/web/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/webroutes"
)

// New refuses a configuration that it can't serve, and never opens a port.
func TestNew(t *testing.T) {
	t.Parallel()

	never := func(context.Context, string, string) (net.Listener, error) {
		t.Error("New opened a listener")

		return nil, net.ErrClosed
	}

	invalid := config(1)
	invalid.Origin += "/"
	unset := deps(config(1), never)
	unset.Permits = nil
	two := config(2)
	two.Addresses[1] = "192.0.2.1"
	refused := deps(two, never)
	refused.Permits = func(address netip.Addr) bool { return address.IsLoopback() }

	for _, test := range []struct {
		deps afaktserver.Deps
		want string
	}{
		{deps(config(2), never), ""},
		{deps(invalid, never), "web.origin"},
		{unset, "unauthenticated-bind: the program"},
		{refused, `unauthenticated-bind: web.addresses "192.0.2.1"`},
	} {
		_, err := afaktserver.New(test.deps)
		if (err == nil) != (test.want == "") ||
			err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("got %v, want %q", err, test.want)
		}
	}
}

// system is the handler of a group. It registers what a browser can use with a
// webroutes.Registry, and a program passes it the module's Routes.
type system struct{}

func (system) RegisterWeb(routes webroutes.Registry) error {
	var result error

	for _, name := range []string{"health", "version"} {
		handler := func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(writer, name)
		}
		pattern := "GET /api/v1/system/" + name
		result = errors.Join(result, routes.Handle(pattern, http.HandlerFunc(handler)))
	}

	return result
}

// A program can leave the logger out. The module then starts and runs, and the two open
// routes answer with what the group's handler registered.
func TestWithoutLogger(t *testing.T) {
	t.Parallel()

	listeners := new(opened)
	with := deps(config(1), listeners.listen)
	with.Log = nil
	built := module(t, with)

	err := new(system).RegisterWeb(built.Routes())
	if err != nil {
		t.Fatal(err)
	}

	err = built.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	stop, ended := run(t, built)

	for _, name := range []string{"health", "version"} {
		got := exchange(t, listeners.listeners[0], "GET /api/v1/system/"+name, right)
		if got.status != http.StatusOK || got.body != name {
			t.Errorf("%s: %d %q", name, got.status, got.body)
		}
	}

	stop()

	err = result(t, ended)
	if err != nil {
		t.Error(err)
	}
}

// Without an origin, nothing listens, and Run still lasts until its context ends, because
// a program stops when a Run returns.
func TestEmptyOrigin(t *testing.T) {
	t.Parallel()

	off := config(1)
	off.Origin = ""
	with := deps(off, func(context.Context, string, string) (net.Listener, error) {
		t.Error("opened a listener")

		return nil, net.ErrClosed
	})
	with.Permits = nil

	built := started(t, with, http.NotFound)
	stop, ended := run(t, built)

	select {
	case err := <-ended:
		t.Fatal("Run returned before its context ended:", err)
	case <-time.After(100 * time.Millisecond):
	}

	stop()

	err := result(t, ended)
	if err != nil {
		t.Error(err)
	}
}

var errBusy = errors.New("in use")

// When the second address can't open, the first doesn't stay open.
func TestSecondAddressFails(t *testing.T) {
	t.Parallel()

	listeners := new(opened)
	second := func(ctx context.Context, network, address string) (net.Listener, error) {
		if len(listeners.listeners) == 1 {
			return nil, errBusy
		}

		return listeners.listen(ctx, network, address)
	}
	built := module(t, deps(config(2), second))

	err := built.Start(t.Context())
	if !errors.Is(err, errBusy) ||
		!strings.Contains(fmt.Sprint(err), "127.0.0.1:8082 of web.addresses") {
		t.Fatal("Start:", err)
	}

	closed(t, listeners.listeners[0])

	err = built.Run(t.Context())
	if err == nil {
		t.Error("Run after a start that failed")
	}
}

// Without a function of its own, the module opens a real port on each configured address,
// and names the one that another program has.
func TestPortInUse(t *testing.T) {
	t.Parallel()

	taken, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || taken == nil {
		panic(err) // t.Fatal doesn't end the flow for nilaway.
	}

	defer func() { _ = taken.Close() }()

	_, port, err := net.SplitHostPort(taken.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		t.Fatal(err)
	}

	busy := config(1)
	busy.Port = uint16(number)

	err = module(t, deps(busy, nil)).Start(t.Context())
	if err == nil || !strings.Contains(err.Error(), "listen on "+taken.Addr().String()) {
		t.Error("Start on a port in use:", err)
	}
}

// Without a function of its own, the module answers on the port that it opened.
func TestOwnListener(t *testing.T) {
	t.Parallel()

	lines := make(chan string, 8)
	free := config(1)
	free.Port = 0
	with := deps(free, nil)
	with.Log = slog.New(slog.NewTextHandler(written(lines), nil))
	built := started(t, with, http.NotFound)
	stop, ended := run(t, built)

	_, address, _ := strings.Cut(strings.TrimSpace(<-lines), "address=")

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", address)
	if err != nil || conn == nil {
		panic(err) // t.Fatal doesn't end the flow for nilaway.
	}

	defer func() { _ = conn.Close() }()

	write(t, conn, "GET / HTTP/1.1\r\nHost: "+host+"\r\nConnection: close\r\n\r\n")

	answer, err := io.ReadAll(conn)
	if err != nil || !strings.HasPrefix(string(answer), "HTTP/1.1 200 OK") {
		t.Errorf("%q: %v", answer, err)
	}

	stop()

	err = result(t, ended)
	if err != nil {
		t.Error(err)
	}
}

// written sends each line of a log to a channel.
type written chan<- string

func (w written) Write(line []byte) (int, error) {
	w <- string(line)

	return len(line), nil
}

// A connection that's still open at the deadline of the drain gets closed, and Run
// returns nil.
func TestOpenConnectionAtDeadline(t *testing.T) {
	t.Parallel()

	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)

	listeners := new(opened)
	stuck := func(http.ResponseWriter, *http.Request) {
		close(entered)
		<-release
	}
	built := started(t, deps(config(1), listeners.listen), stuck)
	stop, ended := run(t, built)
	conn := dial(t, listeners.listeners[0])
	write(t, conn, "GET "+route+" HTTP/1.1\r\n"+right+"\r\n")

	<-entered

	begun := time.Now()

	stop()

	err := result(t, ended)
	if waited := time.Since(begun); err != nil || waited < health.Timeout {
		t.Errorf("ended after %s: %v", waited, err)
	}

	closed(t, listeners.listeners[0])

	// The handler still runs, so only the module can have closed the connection.
	answer, err := io.ReadAll(conn)

	var timeout net.Error
	if len(answer) > 0 || errors.As(err, &timeout) && timeout.Timeout() {
		t.Errorf("the connection is open: %q %v", answer, err)
	}
}

// failing is a listener that fails once broke is closed.
type failing struct {
	net.Listener

	broke chan struct{}
}

var errBroke = errors.New("the listener broke")

func (l failing) Accept() (net.Conn, error) {
	<-l.broke

	return nil, errBroke
}

// When one listener fails, Run ends the other one and returns the error.
func TestListenerFails(t *testing.T) {
	t.Parallel()

	listeners, broke := new(opened), make(chan struct{})
	calls := 0
	second := func(ctx context.Context, network, address string) (net.Listener, error) {
		listener, err := listeners.listen(ctx, network, address)
		if calls++; calls == 2 && err == nil {
			return failing{listener, broke}, nil
		}

		return listener, err
	}
	built := started(t, deps(config(2), second), http.NotFound)
	_, ended := run(t, built)
	got := exchange(t, listeners.listeners[0], "GET /", right)

	if got.status != http.StatusOK {
		t.Fatal("the first listener doesn't answer:", got.status)
	}

	close(broke)

	err := result(t, ended)
	if !errors.Is(err, errBroke) {
		t.Error("Run:", err)
	}

	for _, listener := range listeners.listeners {
		closed(t, listener)
	}
}

// With a context that has ended, Run leaves no port open, and answers nothing.
func TestEndedBeforeRun(t *testing.T) {
	t.Parallel()

	listeners := new(opened)
	built := started(t, deps(config(2), listeners.listen), http.NotFound)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := built.Run(ctx)
	if err != nil {
		t.Error(err)
	}

	for _, listener := range listeners.listeners {
		closed(t, listener)
	}
}
