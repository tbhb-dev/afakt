// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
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

const controlPath = "/v1/control"

// echo is a fake host, which sends back each message of the control stream.
func echo(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != controlPath {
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

// dial opens a session with a fake host, and returns the host's connection too.
func dial(t *testing.T, fake http.HandlerFunc) (*hostconn.Session, net.Conn) {
	t.Helper()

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
		Protocols: &protocols, ReadHeaderTimeout: time.Second, Handler: fake,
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

	// A file without a number doesn't stop a guest.
	sequence := filepath.Join(t.TempDir(), "sequence")
	_ = os.WriteFile(sequence, nil, 0o600)

	ctx, cancel := context.WithCancel(t.Context())
	session, err := hostconn.Connect(ctx, hostconn.Config{
		Guest:        guest,
		Dial:         func(context.Context) (net.Conn, error) { return near, nil },
		SequenceFile: sequence,
	})

	cancel() // The session lasts longer.

	if err != nil || session == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = session.Close() })

	return session, far
}

func TestSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session, far := dial(t, echo)

		echoed(t, session)

		_ = far.Close() // The session dies under the guest.

		_, err := session.Receive()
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

// On a pipe, the host's alert and the guest's first write block each other, so
// only the end of ctx gets the guest back before the handshake's time limit.
func TestConnectEndsWithItsContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, guest, hostErr := shared.New()
		_, other, otherErr := shared.New()

		err := errors.Join(hostErr, otherErr)
		if err != nil {
			t.Fatal(err)
		}

		// The right host, and another workload's certificate.
		guest.ClientCertificate, guest.ClientKey = other.ClientCertificate, other.ClientKey

		near, far := net.Pipe()
		refused := make(chan error)

		go func() {
			_, err := host.Accept(context.Background(), far)
			refused <- err
		}()

		ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
		defer cancel()

		began := time.Now()

		_, err = hostconn.Connect(ctx, hostconn.Config{
			Guest:        guest,
			Dial:         func(context.Context) (net.Conn, error) { return near, nil },
			SequenceFile: filepath.Join(t.TempDir(), "sequence"),
		})

		waited := time.Since(began)
		if !errors.Is(err, context.DeadlineExceeded) || waited != 250*time.Millisecond {
			t.Errorf("connect returned after %v: %v", waited, err)
		}

		if <-refused == nil {
			t.Error("the host took the guest")
		}
	})
}
