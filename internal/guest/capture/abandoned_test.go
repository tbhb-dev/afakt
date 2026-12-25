// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/guest/capture"
)

type pipeConn struct{ r, w net.Conn }

func (p pipeConn) Read(b []byte) (int, error)  { return p.r.Read(b) }  //nolint:wrapcheck // fake
func (p pipeConn) Write(b []byte) (int, error) { return p.w.Write(b) } //nolint:wrapcheck // fake
func (p pipeConn) CloseWrite() error           { return p.w.Close() }  //nolint:wrapcheck // fake
func (p pipeConn) Close() error                { return errors.Join(p.r.Close(), p.w.Close()) }

func pipePair() (pipeConn, pipeConn) {
	r1, w1 := net.Pipe()
	r2, w2 := net.Pipe()

	return pipeConn{r1, w2}, pipeConn{r2, w1}
}

type closeCount struct {
	capture.Conn

	once sync.Once
	done func()
}

func (c *closeCount) Close() error {
	c.once.Do(c.done)

	return c.Conn.Close() //nolint:wrapcheck // fake
}

func startRelay(ctx context.Context, client, upstream capture.Conn, reset func()) <-chan struct{} {
	done := make(chan struct{})
	go func() { capture.Relay(ctx, client, upstream, reset); close(done) }()

	return done
}

func limitedDial(open *atomic.Int64, servers chan<- capture.Conn) capture.DialFunc {
	return capture.Limit(func(context.Context, string, uint16) (capture.Conn, error) {
		open.Add(1)

		upstream, srv := pipePair()
		if servers != nil {
			servers <- srv
		}

		//nolint:exhaustruct_v5 // sync.Once starts ready
		return &closeCount{Conn: upstream, done: func() { open.Add(-1) }}, nil
	})
}

func TestAbandonedConnections(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var open atomic.Int64

		dial := limitedDial(&open, nil)

		for range 64 {
			upstream, err := dial(t.Context(), model, 443)
			if err != nil {
				t.Fatal(err)
			}

			client, peer := pipePair()
			startRelay(t.Context(), peer, upstream, func() { _ = peer.Close() })

			_ = client.Close()
		}

		time.Sleep(capture.HalfCloseTimeout - time.Nanosecond)
		synctest.Wait()

		if _, err := dial(t.Context(), model, 443); open.Load() != 64 ||
			!errors.Is(err, capture.ErrLimit) {
			t.Fatalf("before timeout: %d open, %v", open.Load(), err)
		}

		time.Sleep(time.Nanosecond)
		synctest.Wait()

		if got := open.Load(); got != 0 {
			t.Fatalf("after timeout: %d still open", got)
		}
	})
}

func TestHalfCloseAndIdle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, peer := pipePair()
		upstream, server := pipePair()
		done := startRelay(t.Context(), peer, upstream, func() { _ = peer.Close() })
		_ = client.CloseWrite()

		go func() {
			for _, chunk := range []string{"ok", "!"} {
				time.Sleep(capture.HalfCloseTimeout - time.Nanosecond)

				_, _ = server.Write([]byte(chunk))
			}

			_ = server.Close()
		}()

		if got, err := io.ReadAll(client); err != nil || string(got) != "ok!" {
			t.Fatalf("half-close answer %q, %v", got, err)
		}

		<-done

		idleClient, idlePeer := pipePair()
		idleUp, idleServer := pipePair()
		ctx, cancel := context.WithCancel(t.Context())
		idleDone := startRelay(ctx, idlePeer, idleUp, func() { _ = idlePeer.Close() })

		time.Sleep(2 * capture.HalfCloseTimeout)
		synctest.Wait()

		select {
		case <-idleDone:
			t.Fatal("idle open connection closed")
		default:
		}

		cancel()

		_, _, _ = idleClient.Close(), idleServer.Close(), <-idleDone
	})
}

type bufferedConn struct {
	capture.Conn

	buf chan []byte
	eof atomic.Bool
}

func (b *bufferedConn) Write(data []byte) (int, error) {
	b.buf <- bytes.Clone(data)

	return len(data), nil
}

func (b *bufferedConn) CloseWrite() error {
	b.eof.Store(true)

	return nil
}

func TestServerCloseWhileReaderPauses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const size, tail = 1 << 20, 4 << 15

		answer := bytes.Repeat([]byte("abcd"), size/4)
		client, base := pipePair()
		peer := &bufferedConn{Conn: base, buf: make(chan []byte, 4), eof: atomic.Bool{}}
		upstream, server := pipePair()

		var reset atomic.Bool

		done := startRelay(t.Context(), peer, upstream, func() { reset.Store(true); _ = peer.Close() })
		go func() { _, _ = server.Write(answer); _ = server.Close() }()

		var got []byte
		for _, limit := range []int{size - tail, size} {
			for len(got) < limit {
				got = append(got, <-peer.buf...)
			}

			synctest.Wait()

			if limit < size && !peer.eof.Load() {
				t.Fatal("server close did not finish forwarding")
			}

			time.Sleep(capture.HalfCloseTimeout + 15*time.Second)
		}

		if reset.Load() || !bytes.Equal(got, answer) {
			t.Fatalf("reset=%t got=%d want=%d", reset.Load(), len(got), size)
		}

		_ = client.Close()

		<-done
	})
}

//nolint:cyclop,funlen,gocognit // single property loop
func TestAbandonedSlotsProperty(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		kinds := rapid.SliceOfN(rapid.IntRange(0, 4), 1, 70).Draw(run, "kinds")
		idxs := rapid.SliceOfN(rapid.IntRange(0, 69), len(kinds), len(kinds)).Draw(run, "idxs")
		longs := rapid.SliceOfN(rapid.Bool(), len(kinds), len(kinds)).Draw(run, "longs")

		synctest.Test(t, func(t *testing.T) {
			var open atomic.Int64

			servers := make(chan capture.Conn, 1)
			dial := limitedDial(&open, servers)

			var pairs [][2]capture.Conn

			for pos, kind := range kinds {
				switch {
				case kind == 0:
					full := open.Load() == 64

					upstream, err := dial(t.Context(), model, 443)
					if full && !errors.Is(err, capture.ErrLimit) {
						t.Fatalf("at 64: got %v", err)
					}

					if err == nil {
						client, peer := pipePair()
						startRelay(t.Context(), peer, upstream, func() { _ = peer.Close() })

						go func() { _, _ = io.Copy(io.Discard, client) }()

						pairs = append(pairs, [2]capture.Conn{client, <-servers})
					}
				case kind == 4:
					waits := map[bool]time.Duration{false: time.Second, true: capture.HalfCloseTimeout}
					time.Sleep(waits[longs[pos]])
				case len(pairs) > 0:
					pair := pairs[idxs[pos]%len(pairs)]

					switch kind {
					case 1:
						_ = pair[0].CloseWrite()
					case 2:
						go func() { _, _ = pair[1].Write([]byte("x")) }()
					case 3:
						_ = pair[1].Close()
					}
				}

				synctest.Wait()

				if open.Load() > 64 {
					t.Fatalf("open %d > 64", open.Load())
				}
			}

			for _, pair := range pairs {
				_ = pair[0].Close()
			}

			time.Sleep(capture.HalfCloseTimeout)
			synctest.Wait()

			if open.Load() != 0 {
				t.Fatalf("still open: %d", open.Load())
			}

			for _, pair := range pairs {
				_ = pair[1].Close()
			}
		})
	})
}
