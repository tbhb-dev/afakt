// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
)

const key = "model_socket"

var errRefused = errors.New("refused")

// listening is a listener that fails to accept, and records its end.
type listening struct {
	net.Listener

	closed atomic.Bool
}

func (l *listening) Accept() (net.Conn, error) { return nil, errRefused }

func (l *listening) Close() error {
	l.closed.Store(true)

	return nil
}

// fakes are the parts that a server supplies, and what they were asked.
type fakes struct {
	supervisorlink.Options

	listened atomic.Bool
}

// newFakes returns options for a socket in a new folder, where each part succeeds.
func newFakes(t *testing.T, listener net.Listener) *fakes {
	t.Helper()

	f := new(fakes)
	f.Options = supervisorlink.Options{
		Enabled: true, Path: filepath.Join(t.TempDir(), "link.sock"), API: "", Key: key,
		Validate: func(string) error { return nil },
		Own:      anyone,
		Listen: func(context.Context, string) (net.Listener, error) {
			f.listened.Store(true)

			return listener, nil
		},
		Add:     func(string, string) error { return nil },
		Present: func(context.Context, ...string) bool { return true },
		Count:   func(next http.Handler) http.Handler { return next },
		Checks:  map[string]func(context.Context) bool{},
	}

	return f
}

func quiet() (*slog.Logger, *bytes.Buffer) {
	var logs bytes.Buffer

	return slog.New(slog.NewTextHandler(&logs, nil)), &logs
}

// Without a gateway, or when the server doesn't take model requests, there's no socket and
// no check, and the function that stops it does nothing.
func TestStartOff(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		gateway supervisorlink.Gateway
		enabled bool
	}{"no gateway": {nil, true}, "disabled": {gateway(echo), false}} {
		f := newFakes(t, nil)
		f.Enabled = test.enabled

		log, logs := quiet()
		supervisorlink.Start(t.Context(), log, f.Options, test.gateway)()

		if f.listened.Load() || len(f.Checks) != 0 || logs.Len() != 0 {
			t.Errorf("%s: listened %t, checks %d, log %q", name, f.listened.Load(), len(f.Checks), logs)
		}
	}
}

// A socket that doesn't open or can't be tracked leaves the server running, with a warning
// and a check that stays false. A listener that was opened is closed again.
func TestStartRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		change func(*fakes)
		closed bool
	}{
		"API's socket": {func(f *fakes) { f.API = strings.ToUpper(f.Path) }, false},
		"invalid":      {func(f *fakes) { f.Validate = func(string) error { return errRefused } }, false},
		"no socket": {func(f *fakes) {
			f.Listen = func(context.Context, string) (net.Listener, error) { return nil, errRefused }
		}, false},
		"not tracked": {func(f *fakes) { f.Add = func(string, string) error { return errRefused } }, true},
	} {
		listener := new(listening)
		f := newFakes(t, listener)
		test.change(f)

		log, logs := quiet()
		supervisorlink.Start(t.Context(), log, f.Options, gateway(echo))()

		check, has := f.Checks[key]

		if !has || check(t.Context()) || !strings.Contains(logs.String(), "no model requests") ||
			listener.closed.Load() != test.closed {
			t.Errorf("%s: check present %t, closed %t, log %q", name, has, listener.closed.Load(), logs)
		}
	}
}

// A socket that stops accepting ends only the model requests: the server logs it and
// stops without waiting.
func TestStartServeFails(t *testing.T) {
	t.Parallel()

	f := newFakes(t, new(listening))
	log, logs := quiet()

	supervisorlink.Start(t.Context(), log, f.Options, gateway(echo))()

	if !strings.Contains(logs.String(), "model requests from local workloads ended") {
		t.Errorf("log %q", logs)
	}
}

// Each model request counts until its answer ends, and the check is true once the socket
// is open and tracked.
func TestStartCounts(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	var running atomic.Int32

	entered, release := make(chan struct{}), make(chan struct{})
	answer := gateway(func(_ context.Context, writer http.ResponseWriter, _ io.Reader, _ string) {
		close(entered)
		_ = http.NewResponseController(writer).Flush()

		<-release
	})

	f := newFakes(t, nil)
	f.Listen = func(ctx context.Context, path string) (net.Listener, error) {
		var lc net.ListenConfig

		return lc.Listen(ctx, "unix", path)
	}
	f.Count = func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			running.Add(1)
			defer running.Add(-1)

			next.ServeHTTP(writer, request)
		})
	}

	log, _ := quiet()
	stop := supervisorlink.Start(t.Context(), log, f.Options, answer)

	check := f.Checks[key]
	if check == nil || !check(t.Context()) {
		t.Fatal("the check isn't true after the socket opened and was tracked")
	}

	client := fixture{client: clientTo(f.Path), stop: nil, done: nil}
	status := make(chan int, 1)

	go func() {
		got, _, _ := client.fetch(t, route, "hi", nil)
		status <- got
	}()

	<-entered

	if got := running.Load(); got != 1 {
		t.Errorf("%d requests during the answer, want 1", got)
	}

	close(release)
	<-status
	stop()

	if got := running.Load(); got != 0 {
		t.Errorf("%d requests after the answer, want 0", got)
	}
}
