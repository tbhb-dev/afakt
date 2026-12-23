// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// one is a listener with one connection, which has authenticated already.
type one chan net.Conn

func (l one) Accept() (net.Conn, error) {
	conn, ok := <-l
	if !ok {
		return nil, net.ErrClosed
	}

	return conn, nil
}

func (one) Close() error { return nil }

func (one) Addr() net.Addr { return &net.UnixAddr{Name: "memory", Net: "unix"} }

// echo is a fake host, which sends back each message of the control stream.
func echo(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/v1/control" {
		_, _ = io.WriteString(writer, `{"later":true}`) // a guest ignores it

		return
	}

	flush := http.NewResponseController(writer)
	_ = flush.Flush()

	for {
		message, err := shared.ReadMessage(request.Body)
		if err != nil || shared.WriteMessage(writer, message) != nil {
			return
		}

		_ = flush.Flush()
	}
}

func TestSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, guest, err := shared.New()
		if err != nil {
			t.Fatal(err)
		}

		near, far := net.Pipe()
		listener := make(one, 1)

		var protocols http.Protocols

		protocols.SetUnencryptedHTTP2(true)

		//nolint:exhaustruct_v5 // the fields that matter
		server := &http.Server{
			Protocols: &protocols, ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(echo),
		}

		go func() {
			secured, err := host.Accept(context.Background(), far)
			if err == nil {
				listener <- struct{ net.Conn }{secured} // hides TLS from net/http
			}

			close(listener)
		}()

		go func() { _ = server.Serve(listener) }()

		t.Cleanup(func() { _ = server.Close() })

		ctx, cancel := context.WithCancel(t.Context())
		session, err := hostconn.Connect(ctx, hostconn.Config{
			Guest:        guest,
			Dial:         func(context.Context) (net.Conn, error) { return near, nil },
			SequenceFile: filepath.Join(t.TempDir(), "sequence"),
		})

		cancel() // The session lasts longer.

		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = session.Close() })

		echoed(t, session)

		_ = far.Close() // The session dies under the guest.

		_, err = session.Receive()
		if err == nil {
			t.Error("received on a lost session")
		}

		synctest.Wait()

		if session.Send([]byte("late")) == nil {
			t.Error("sent on a lost session")
		}
	})
}

func echoed(t *testing.T, session *hostconn.Session) {
	t.Helper()

	err := session.Send([]byte("ping"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := session.Receive()
	if err != nil || string(got) != "ping" {
		t.Errorf("received %q: %v", got, err)
	}
}
