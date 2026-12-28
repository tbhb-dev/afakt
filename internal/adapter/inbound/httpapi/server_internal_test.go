// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

// unwatched has no files to watch.
type unwatched struct{ Files }

func (unwatched) Watch(service context.Context, _ time.Duration) { <-service.Done() }

// A listener that fails stops the other one, and its error comes back.
func TestFailedListener(t *testing.T) {
	t.Parallel()

	var listen net.ListenConfig

	failed, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	_ = failed.Close()

	other, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	server := new(Server)
	server.Files = unwatched{nil}

	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()

	err = server.serveAll(ctx, slog.New(slog.DiscardHandler), []net.Listener{failed, other},
		http.NotFoundHandler())
	if !errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
		t.Errorf("got %v, and the other listener stopped in time: %t", err, ctx.Err() == nil)
	}

	_, err = other.Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("the other listener is still open: %v", err)
	}
}
