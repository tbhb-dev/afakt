// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package retry_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

const silence = 300 * time.Millisecond

// get reads the whole answer of a server.
func get(ctx context.Context, t *testing.T, handler http.HandlerFunc) (string, error) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := retry.NewHTTPClient(nil, silence).Do(req)
	if err != nil {
		return "", errors.Join(err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)

	return string(data), errors.Join(err)
}

// send writes data at once.
func send(writer http.ResponseWriter, data string) {
	_, _ = io.WriteString(writer, data)
	_ = http.NewResponseController(writer).Flush()
}

func TestSilence(t *testing.T) {
	t.Parallel()

	stay := func(_ http.ResponseWriter, req *http.Request) { <-req.Context().Done() }
	other := httptest.NewServer(http.HandlerFunc(stay))
	t.Cleanup(other.Close)

	leave := http.RedirectHandler(other.URL, http.StatusFound).ServeHTTP

	for name, item := range map[string]struct {
		limit  time.Duration
		answer http.HandlerFunc
		got    string
		want   error
	}{
		// The whole takes several times the silence, and each pause is well under it.
		"slow": {limit, func(writer http.ResponseWriter, _ *http.Request) {
			for range 8 {
				time.Sleep(silence / 3)
				send(writer, "x")
			}
		}, "xxxxxxxx", nil},
		"before the answer": {limit, stay, "", retry.ErrSilent},
		"after a redirect":  {limit, leave, "", retry.ErrSilent},
		"in the body": {limit, func(writer http.ResponseWriter, req *http.Request) {
			send(writer, "x")
			<-req.Context().Done()
		}, "x", retry.ErrSilent},
		"at the limit": {silence / 3, stay, "", context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var got string

			opts := options(nil, 1, item.limit)
			err := retry.Call(t.Context(), opts, func(ctx context.Context) error {
				var err error

				got, err = get(ctx, t, item.answer)

				return err
			})

			// Only the limit has the caller's failure mode.
			_, named := faults.Of(err)
			if got != item.got || !errors.Is(err, item.want) || named != (item.limit < silence) ||
				errors.Is(err, retry.ErrSilent) != errors.Is(item.want, retry.ErrSilent) {
				t.Errorf("got %q and %v, want %q and %v", got, err, item.got, item.want)
			}
		})
	}
}

// A caller that cancels gets that, and not a silent connection.
func TestSilenceCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	_ = retry.Call(ctx, options(nil, 1, limit), func(ctx context.Context) error {
		_, err := get(ctx, t, func(_ http.ResponseWriter, req *http.Request) {
			cancel()
			<-req.Context().Done()
		})
		if !errors.Is(err, context.Canceled) || errors.Is(err, retry.ErrSilent) {
			t.Errorf("got %v, want only the cancel", err)
		}

		return err
	})
}

// closer notes that somebody closed a request's body.
type closer struct {
	io.Reader

	closed atomic.Bool
}

func (c *closer) Close() error {
	c.closed.Store(true)

	return nil
}

func TestOutside(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the request reached the server")
	}))
	t.Cleanup(server.Close)

	body := new(closer)
	body.Reader = strings.NewReader("x")

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, body)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := retry.NewHTTPClient(server.Client().Transport, silence).Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	if !errors.Is(err, retry.ErrOutside) || !body.closed.Load() {
		t.Errorf("got %v, and the body is closed: %t", err, body.closed.Load())
	}
}
