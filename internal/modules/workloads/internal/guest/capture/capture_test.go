// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
)

const model = "llm.afakt.internal"

var errRefused = errors.New("refused")

// The errortype analyzer needs this to check errors.Is with an Errno.
var _ error = syscall.Errno(0)

type names map[netip.Addr]string

func (n names) Name(address netip.Addr) (string, bool) {
	name, ok := n[address]

	return name, ok
}

type call struct {
	name string
	port uint16
}

// serve runs the capture on a loopback address, which stands for the
// destination that the rules preserve.
func serve(t *testing.T, address string, table names, dial capture.DialFunc) netip.AddrPort {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(
		t.Context(), "tcp", net.JoinHostPort(address, "0"),
	)
	if err != nil || listener == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	served := netip.MustParseAddrPort(listener.Addr().String())
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		capture.Serve(ctx, listener, table, dial)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	return served
}

func connect(t *testing.T, to netip.AddrPort) *net.TCPConn {
	t.Helper()

	conn, err := net.DialTCP("tcp", nil, net.TCPAddrFromAddrPort(to))
	if err != nil || conn == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	closeAfter(t, conn)

	return conn
}

func closeAfter(t *testing.T, closer io.Closer) {
	t.Helper()
	t.Cleanup(func() { _ = closer.Close() })
}

// wantReset connects and expects a reset, which can arrive before the connect
// returns or at the first read.
func wantReset(t *testing.T, to netip.AddrPort) {
	t.Helper()

	conn, err := net.DialTCP("tcp", nil, net.TCPAddrFromAddrPort(to))
	if err == nil && conn != nil {
		closeAfter(t, conn)

		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, err = conn.Read(make([]byte, 1))
	}

	if !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("got %v, want a reset", err)
	}
}

// upstream returns a dial function whose connections reach a server on
// loopback, which answers once the guest has ended what it sends.
func upstream(t *testing.T, calls chan<- call) capture.DialFunc {
	t.Helper()

	server, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || server == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	address := netip.MustParseAddrPort(server.Addr().String())
	closeAfter(t, server)

	go func() {
		for {
			conn, err := server.Accept()
			if err != nil {
				return
			}

			request, err := io.ReadAll(conn)
			if err == nil {
				_, _ = conn.Write(append([]byte("answer to "), request...))
			}

			_ = conn.Close()
		}
	}()

	return func(_ context.Context, name string, port uint16) (capture.Conn, error) {
		calls <- call{name, port}

		return net.DialTCP("tcp", nil, net.TCPAddrFromAddrPort(address))
	}
}

// exchange sends a request, ends it and reads the whole answer.
func exchange(t *testing.T, client *net.TCPConn) {
	t.Helper()

	_, err := client.Write([]byte("request"))
	if err != nil {
		t.Fatal(err)
	}

	err = client.CloseWrite()
	if err != nil {
		t.Fatal(err)
	}

	answer, err := io.ReadAll(client)
	if err != nil || string(answer) != "answer to request" {
		t.Fatalf("answer %q, %v", answer, err)
	}
}

func TestNamedAddress(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"127.0.0.1", "::1"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			calls := make(chan call, 1)
			table := names{netip.MustParseAddr(address): model}
			destination := serve(t, address, table, upstream(t, calls))
			exchange(t, connect(t, destination))

			if got := <-calls; got != (call{model, destination.Port()}) {
				t.Fatalf("dialed %v", got)
			}
		})
	}
}

func TestBareAddress(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"127.0.0.1", "::1"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			calls := make(chan call, 1)
			destination := serve(t, address, names{}, upstream(t, calls))
			exchange(t, connect(t, destination))

			if got := <-calls; got != (call{address, destination.Port()}) {
				t.Fatalf("dialed %v", got)
			}
		})
	}
}

func TestRefusedDial(t *testing.T) {
	t.Parallel()

	table := names{netip.MustParseAddr("127.0.0.1"): model}
	dial := func(ctx context.Context, _ string, _ uint16) (capture.Conn, error) {
		if _, limited := ctx.Deadline(); !limited {
			t.Error("dialed without a time limit")
		}

		return nil, errRefused
	}

	wantReset(t, serve(t, "127.0.0.1", table, dial))
}

// cut fails to read the answer.
type cut struct{ capture.Conn }

func (cut) Read([]byte) (int, error) { return 0, errRefused }

func TestCutAnswer(t *testing.T) {
	t.Parallel()

	calls := make(chan call, 1)
	good := upstream(t, calls)
	dial := func(ctx context.Context, name string, port uint16) (capture.Conn, error) {
		conn, err := good(ctx, name, port)

		return cut{conn}, err
	}
	table := names{netip.MustParseAddr("127.0.0.1"): model}

	wantReset(t, serve(t, "127.0.0.1", table, dial))
}
