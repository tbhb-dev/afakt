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
	"sync/atomic"
	"time"
)

const (
	// maxTunnels is the most CONNECT streams of one workload.
	maxTunnels = 64
	// tunnelWriteTimeout is how long one write of a tunnel may take, to the
	// guest or to the other side.
	tunnelWriteTimeout = 2 * time.Second
	tunnelChunk        = maxFrameBytes
	maxNameBytes       = 253
)

var hostName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Conn is the other side of a tunnel. CloseWrite ends what it receives.
type Conn interface {
	net.Conn
	CloseWrite() error
}

// Dial connects a tunnel to the name and port that the guest asked for. The
// name is as the guest sent it, checked for its form and length only, so Dial
// decides whether the guest may reach it. Dial has to return when ctx ends.
type Dial func(ctx context.Context, name string, port uint16) (Conn, error)

// target splits the authority of a CONNECT.
func target(authority string) (string, uint16, bool) {
	name, digits, err := net.SplitHostPort(authority)
	if err != nil || len(name) > maxNameBytes {
		return "", 0, false
	}

	port, err := strconv.ParseUint(digits, 10, 16)
	address, notIP := netip.ParseAddr(name)
	formed := hostName.MatchString(name) || (notIP == nil && address.Zone() == "")

	return name, uint16(port), err == nil && port > 0 && formed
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

	upstream, err := s.server.config.Dial(request.Context(), name, port)
	if err != nil {
		refuse(writer, http.StatusBadGateway)

		return
	}

	relay(writer, request, upstream)
}

// refuse answers a stream with a status alone.
func refuse(writer http.ResponseWriter, status int) {
	deadline(writer, time.Now().Add(tunnelWriteTimeout))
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
func relay(writer http.ResponseWriter, request *http.Request, upstream Conn) {
	defer func() { _ = upstream.Close() }()

	// The context ends with the stream and with the session.
	stop := context.AfterFunc(request.Context(), func() { _ = upstream.Close() })
	defer stop()

	var broken atomic.Bool

	uploaded := make(chan struct{})

	go func() {
		defer close(uploaded)

		if upload(upstream, request.Body) != nil {
			broken.Store(true) // before Close, which ends the download
			_ = upstream.Close()
		}
	}()

	err := download(writer, upstream)
	failed := err != nil || broken.Load()

	// Both unblock the upload.
	_ = upstream.Close()
	_ = request.Body.Close()

	<-uploaded

	if failed {
		panic(http.ErrAbortHandler)
	}

	// The end of the stream is a write too.
	deadline(writer, time.Now().Add(tunnelWriteTimeout))
}

// plain hides what would let io.CopyBuffer pass by its buffer.
type plain struct{ io.Reader }

// timed puts a deadline on each write to the other side.
type timed struct{ Conn }

func (t timed) Write(data []byte) (int, error) {
	_ = t.SetWriteDeadline(time.Now().Add(tunnelWriteTimeout))

	return t.Conn.Write(data) //nolint:wrapcheck // a Conn passes timeouts through unchanged
}

// stream sends each write to the guest at once, within a deadline.
type stream struct{ http.ResponseWriter }

func (s stream) Write(data []byte) (int, error) {
	deadline(s.ResponseWriter, time.Now().Add(tunnelWriteTimeout))
	// A deadline that stays would reset an idle stream.
	defer deadline(s.ResponseWriter, time.Time{})

	n, err := s.ResponseWriter.Write(data)
	if err == nil {
		err = http.NewResponseController(s.ResponseWriter).Flush()
	}

	return n, err //nolint:wrapcheck // only its being there matters
}

func upload(upstream Conn, body io.Reader) error {
	_, err := io.CopyBuffer(timed{upstream}, plain{body}, make([]byte, tunnelChunk))
	if err == nil {
		// If this fails, the other side is gone, and the download ends.
		_ = upstream.SetWriteDeadline(time.Now().Add(tunnelWriteTimeout))
		_ = upstream.CloseWrite()
	}

	return err //nolint:wrapcheck // only its being there matters
}

// download sends the answer, and returns nil at its end.
func download(writer http.ResponseWriter, upstream io.Reader) error {
	out := stream{writer}

	_, err := out.Write(nil) // the status, so the guest knows that the tunnel is open
	if err == nil {
		_, err = io.CopyBuffer(out, plain{upstream}, make([]byte, tunnelChunk))
	}

	return err //nolint:wrapcheck // as above
}
