// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// maxTunnels is the most CONNECT streams of one workload.
	maxTunnels = 64
	// refuseWriteTimeout is how long the answer to a refused CONNECT may take.
	refuseWriteTimeout = 2 * time.Second
	// defaultWriteTimeout is how long one write of a tunnel may take, to the
	// guest or to the other side, unless the other side is a WriteTimeout.
	defaultWriteTimeout = 2 * time.Minute
	// maxWriteTimeout is the longest limit that the other side can ask for.
	maxWriteTimeout = 5 * time.Minute
	maxNameBytes    = 253
)

var hostName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Conn is the other side of a tunnel. CloseWrite ends what it receives.
type Conn interface {
	net.Conn
	CloseWrite() error
}

// WriteTimeout is a Conn that sets how long one write of its tunnel may take,
// in both directions. Zero or less means 2 minutes, and more than 5 minutes
// means 5.
type WriteTimeout interface {
	WriteTimeout() time.Duration
}

// writeLimit is the limit of one write of a tunnel to upstream.
func writeLimit(upstream Conn) time.Duration {
	if own, ok := upstream.(WriteTimeout); ok && own.WriteTimeout() > 0 {
		return min(own.WriteTimeout(), maxWriteTimeout)
	}

	return defaultWriteTimeout
}

// Dialer connects a tunnel to the name and port that the guest asked for. The
// name is as the guest sent it, checked for its form and length only, so Dial
// decides whether the guest may reach it. Dial has to return when ctx ends.
type Dialer interface {
	Dial(ctx context.Context, name string, port uint16) (interface {
		net.Conn
		CloseWrite() error
	}, error)
}

// target splits the authority of a CONNECT.
func target(authority string) (string, uint16, bool) {
	name, digits, err := net.SplitHostPort(authority)
	if err != nil || len(name) > maxNameBytes {
		return "", 0, false
	}

	port, err := strconv.ParseUint(digits, 10, 16)
	address, notIP := netip.ParseAddr(name)
	// A name, or an IP address without a zone.
	return name, uint16(port), err == nil && port > 0 &&
		(hostName.MatchString(name) || (notIP == nil && address.Zone() == ""))
}

// connect serves one CONNECT stream. It returns only once nothing uses the
// stream anymore.
func (s *session) connect(writer http.ResponseWriter, request *http.Request) {
	name, port, ok := target(request.Host)
	if !ok {
		refuse(writer, http.StatusBadRequest)

		return
	}

	select {
	case s.server.tunnels <- struct{}{}:
		defer func() { <-s.server.tunnels }()
	default:
		refuse(writer, http.StatusServiceUnavailable)

		return
	}

	upstream, err := s.server.config.Dial.Dial(request.Context(), name, port)
	if err != nil {
		refuse(writer, http.StatusBadGateway)

		return
	}

	relay(writer, request, upstream)
}

// refuse answers a stream with a status alone.
func refuse(writer http.ResponseWriter, status int) {
	deadline(writer, time.Now().Add(refuseWriteTimeout))
	writer.WriteHeader(status)
}

// deadline sets the write deadline of a stream. Only its handler calls it, on
// net/http's own writer, so it can't fail.
func deadline(writer http.ResponseWriter, at time.Time) {
	_ = http.NewResponseController(writer).SetWriteDeadline(at)
}

// relay copies both ways until the answer of the other side ends, because
// net/http can't end a response and go on reading the request. A failure on
// either side resets the stream.
//
//nolint:funlen // existing relay plus half-close idle timer
func relay(writer http.ResponseWriter, request *http.Request, upstream Conn) {
	var closing sync.Once

	closeUpstream := func(abort bool) {
		closing.Do(func() {
			if tcp, ok := upstream.(*net.TCPConn); abort && ok {
				_ = tcp.SetLinger(0)
			}

			_ = upstream.Close()
		})
	}

	// The context ends with the stream and with the session.
	stop := context.AfterFunc(request.Context(), func() { closeUpstream(true) })
	defer stop()

	limit := writeLimit(upstream)

	var broken, uploaded atomic.Bool

	idle := time.AfterFunc(limit, func() { broken.Store(true); closeUpstream(true) })
	idle.Stop()

	defer idle.Stop()

	var uploading sync.WaitGroup

	uploading.Go(func() {
		buffer := make([]byte, maxFrameBytes)

		_, err := io.CopyBuffer(timed{upstream, limit}, plain{request.Body}, buffer)
		if err != nil || request.Context().Err() != nil {
			broken.Store(true) // before Close, which ends the download

			closeUpstream(true)

			return
		}

		// All request bytes reached the destination connection.
		uploaded.Store(true)

		err = upstream.CloseWrite()
		if err != nil {
			broken.Store(true)
			closeUpstream(true)

			return
		}

		idle.Reset(limit)
	})

	out := stream{writer, limit, &uploaded, idle}

	_, err := out.Write(nil) // the status, so the guest knows that the tunnel is open
	if err == nil {
		_, err = io.CopyBuffer(out, plain{upstream}, make([]byte, maxFrameBytes))
	}

	failed := err != nil || broken.Load()

	// Both unblock the upload.
	closeUpstream(failed || !uploaded.Load())

	_ = request.Body.Close()

	uploading.Wait()

	if failed {
		panic(http.ErrAbortHandler)
	}

	// The end of the stream is a write too.
	deadline(writer, time.Now().Add(limit))
}

// plain hides what would let io.CopyBuffer pass by its buffer.
type plain struct{ io.Reader }

// timed puts a deadline on each write to the other side.
type timed struct {
	Conn

	limit time.Duration
}

func (t timed) Write(data []byte) (int, error) {
	_ = t.SetWriteDeadline(time.Now().Add(t.limit))
	defer func() { _ = t.SetWriteDeadline(time.Time{}) }()

	return t.Conn.Write(data) //nolint:wrapcheck // a Conn passes timeouts through unchanged
}

// stream sends each write to the guest at once, within a deadline.
type stream struct {
	http.ResponseWriter

	limit    time.Duration
	uploaded *atomic.Bool
	idle     *time.Timer
}

func (s stream) Write(data []byte) (int, error) {
	if len(data) > 0 && s.uploaded.Load() {
		s.idle.Reset(s.limit)
	}

	deadline(s.ResponseWriter, time.Now().Add(s.limit))
	// A deadline that stays would reset an idle stream.
	defer deadline(s.ResponseWriter, time.Time{})

	n, err := s.ResponseWriter.Write(data)
	if err == nil {
		err = http.NewResponseController(s.ResponseWriter).Flush()
	}

	return n, err //nolint:wrapcheck // only its being there matters
}
