// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire"
)

const (
	retryDelay = 100 * time.Millisecond
	// writeTimeout is how long a message may wait for a host to read, and
	// pingTimeout how long a host may take to answer a PING. A busy or sleeping
	// machine pauses for that long without losing the session.
	writeTimeout = time.Minute
	pingTimeout  = time.Minute
	pingInterval = 5 * time.Second
	// What the host can send ahead on one stream, and on all 144 together.
	streamWindow     = 64 << 10
	connectionWindow = 144 * streamWindow
	sequenceMode     = 0o600
)

var errStatus = errors.New("unexpected status")

// Config is what Connect needs to reach the host.
type Config struct {
	Guest shared.Guest
	// Dial opens a new connection to the host, over vsock in a VM.
	Dial func(context.Context) (net.Conn, error)
	// SequenceFile holds the number of the newest session. It has to outlast a
	// restart of this program, or the host refuses the guest until it boots
	// again. Its folder exists.
	SequenceFile string
}

// Session is an open guest connection.
type Session struct {
	raw     net.Conn // the connection under TLS
	client  *http.ClientConn
	control io.ReadCloser // messages from the host

	mu     sync.Mutex // one message at a time
	sender *io.PipeWriter
}

// Connect opens the session, and tries again until that works or ctx ends. The
// session doesn't end with ctx.
func Connect(ctx context.Context, config Config) (*Session, error) {
	for {
		session, err := attempt(ctx, config)
		if err == nil {
			return session, nil
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("connect to the host: %w: %w", context.Cause(ctx), err)
		case <-time.After(retryDelay):
		}
	}
}

// Receive returns the next message of the control stream. It has one caller at
// a time. After an error, the session is lost.
func (s *Session) Receive() ([]byte, error) {
	return shared.ReadMessage(s.control) //nolint:wrapcheck // it says what failed
}

// Send sends one message on the control stream. It's safe for concurrent use.
// A host that doesn't read it in time loses the session.
func (s *Session) Send(message []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// A host can answer pings and still not read, which blocks the write.
	deadline := time.AfterFunc(writeTimeout, s.end)
	defer deadline.Stop()

	return shared.WriteMessage(s.sender, message) //nolint:wrapcheck // it says what failed
}

// Close ends the session. It doesn't wait for the host.
func (s *Session) Close() error {
	err := s.raw.Close()
	_ = s.client.Close() // the connection under it is closed already

	return err //nolint:wrapcheck // a Conn passes its errors through unchanged
}

func (s *Session) end() { _ = s.Close() }

func attempt(ctx context.Context, config Config) (*Session, error) {
	// The number is stored before the dial, so that no restart reuses one.
	seq, err := nextSequence(config.SequenceFile)
	if err != nil {
		return nil, err
	}

	conn, err := config.Dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	secured, err := config.Guest.Connect(ctx, conn)
	if err != nil {
		return nil, fmt.Errorf("authenticate: %w", err)
	}

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true) // inside the TLS that's already there

	//nolint:exhaustruct_v5 // the fields that matter
	transport := &http.Transport{
		Protocols:   &protocols,
		DialContext: func(context.Context, string, string) (net.Conn, error) { return secured, nil },
		HTTP2: &http.HTTP2Config{ //nolint:exhaustruct_v5 // the rest are Go's defaults
			MaxReceiveBufferPerStream:     streamWindow,
			MaxReceiveBufferPerConnection: connectionWindow,
			SendPingTimeout:               pingInterval,
			PingTimeout:                   pingTimeout,
		},
	}

	client, err := startHTTP2(ctx, transport, secured.NetConn())
	if err != nil {
		return nil, err
	}

	//nolint:exhaustruct_v5 // no stream yet
	session := &Session{raw: secured.NetConn(), client: client}

	err = session.open(ctx, seq)
	if err != nil {
		session.end()

		return nil, err
	}

	return session, nil
}

// startHTTP2 starts HTTP/2 on the connection that transport dials, over raw.
func startHTTP2(
	ctx context.Context, transport *http.Transport, raw net.Conn,
) (*http.ClientConn, error) {
	// A host that refuses this guest may be sending its alert while HTTP/2 sends
	// its first bytes, and then neither end reads. Closing the connection at the
	// end of ctx breaks that. A session outlasts ctx, so this stops once HTTP/2
	// has started.
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })

	client, err := transport.NewClientConn(ctx, "http", "host:80")
	if !stop() {
		err = errors.Join(context.Cause(ctx), err)
	}

	if err != nil {
		_ = raw.Close()

		return nil, fmt.Errorf("start HTTP/2: %w", err)
	}

	return client, nil
}

// open says hello and then opens the control stream.
func (s *Session) open(ctx context.Context, seq int) (failure error) {
	stop := context.AfterFunc(ctx, s.end)
	defer func() {
		if !stop() {
			failure = errors.Join(context.Cause(ctx), failure)
		}
	}()

	body, err := json.Marshal(guestv1.HelloParams{SessionSeq: seq})
	if err != nil {
		return fmt.Errorf("hello: %w", err)
	}

	answer, err := s.post(ctx, "/v1/hello", "", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("hello: %w", err)
	}

	body, err = io.ReadAll(io.LimitReader(answer, shared.MaxMessage+1))
	_ = answer.Close()

	if err == nil {
		_, err = wire.DecodeHelloResult(body)
	}

	if err != nil {
		return fmt.Errorf("hello: %w", err)
	}

	reader, writer := io.Pipe()

	// The stream lasts as long as the session, and not only as long as ctx.
	s.control, err = s.post(context.WithoutCancel(ctx), "/v1/control", "", reader)
	if err != nil {
		return fmt.Errorf("control stream: %w", err)
	}

	s.sender = writer

	return nil
}

// post returns the body of a 200 response.
func (s *Session) post(
	ctx context.Context,
	path, tunnelID string,
	body io.Reader,
) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://host"+path, body)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}

	if tunnelID != "" {
		request.Header.Set("Afakt-Tunnel", tunnelID)
	}

	response, err := s.client.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("send: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()

		return nil, fmt.Errorf("%w %d", errStatus, response.StatusCode)
	}

	return response.Body, nil
}

// nextSequence stores and returns the number after the one in the file. A file
// that holds no number starts again from 0: the host refuses the numbers that
// it has seen, and the next attempt takes the next one.
func nextSequence(path string) (int, error) {
	var last int

	data, err := os.ReadFile(path) //nolint:gosec // The caller's own file.
	if err == nil {
		last, _ = strconv.Atoi(string(data)) // 0 without a number
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}

	// A rename, so that a restart never finds half a number.
	if err == nil {
		err = os.WriteFile(path+".new", []byte(strconv.Itoa(last+1)), sequenceMode)
	}

	if err == nil {
		err = os.Rename(path+".new", path)
	}

	if err != nil {
		return 0, fmt.Errorf("session number: %w", err)
	}

	return last + 1, nil
}
