// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
)

var (
	errPeer  = errors.New("not the guest of this boot")
	errAgain = errors.New("the host never dials a guest again")
)

// Identity is what the host holds for the link of one boot of one workload.
type Identity struct {
	Certificate tls.Certificate // The host's certificate and key, which never go into the guest.
	Guest       []byte          // DER. The one certificate that the host accepts.
}

// ContainerCalls are the calls on containers.
type ContainerCalls interface {
	CreateContainerWithResponse(
		ctx context.Context, body ContainerCreate, editors ...RequestEditorFn,
	) (*CreateContainerResponse, error)
	StartContainerWithResponse(
		ctx context.Context, name ContainerName, body ContainerStart, editors ...RequestEditorFn,
	) (*StartContainerResponse, error)
	SignalContainerWithResponse(
		ctx context.Context, name ContainerName, body Signal, editors ...RequestEditorFn,
	) (*SignalContainerResponse, error)
	ContainerExitWithResponse(
		ctx context.Context, name ContainerName, editors ...RequestEditorFn,
	) (*ContainerExitResponse, error)
}

// TaskCalls are the calls on commands and main processes.
type TaskCalls interface {
	ExecWithResponse(
		ctx context.Context,
		body Exec,
		editors ...RequestEditorFn,
	) (*ExecResponse, error)
	ResizeTaskWithResponse(
		ctx context.Context, id TaskId, body TtySize, editors ...RequestEditorFn,
	) (*ResizeTaskResponse, error)
	SignalTaskWithResponse(
		ctx context.Context, id TaskId, body Signal, editors ...RequestEditorFn,
	) (*SignalTaskResponse, error)
	EndTaskInputWithResponse(
		ctx context.Context, id TaskId, editors ...RequestEditorFn,
	) (*EndTaskInputResponse, error)
	TaskExitWithResponse(
		ctx context.Context,
		id TaskId,
		editors ...RequestEditorFn,
	) (*TaskExitResponse, error)
	CancelCallWithResponse(
		ctx context.Context, id TaskId, editors ...RequestEditorFn,
	) (*CancelCallResponse, error)
}

// MachineCalls are the calls on the guest as a whole, and the closing of a program's connection.
type MachineCalls interface {
	HealthWithResponse(ctx context.Context, editors ...RequestEditorFn) (*HealthResponse, error)
	HydrateWorkspaceWithResponse(
		ctx context.Context, body Hydrate, editors ...RequestEditorFn,
	) (*HydrateWorkspaceResponse, error)
	SyncClockWithResponse(
		ctx context.Context,
		body Clock,
		editors ...RequestEditorFn,
	) (*SyncClockResponse, error)
	ShutdownWithResponse(
		ctx context.Context, body Shutdown, editors ...RequestEditorFn,
	) (*ShutdownResponse, error)
	CloseConnectionWithResponse(
		ctx context.Context, id ConnectionId, editors ...RequestEditorFn,
	) (*CloseConnectionResponse, error)
}

// API has the calls whose answers come whole and bounded. The calls with streams are methods of Session, so the
// generated calls that would read a stream whole aren't here.
type API interface {
	ContainerCalls
	TaskCalls
	MachineCalls
}

// Session is the host's end of the link of one boot. The guest dialed, and nothing dials it again.
type Session struct {
	API // the calls that aren't streams

	raw    net.Conn // the connection under TLS, or the plain one
	scheme string
	conn   *http.ClientConn
	calls  *ClientWithResponses
	sends  *transport    // what calls sends on, and what a relay sends on
	slots  chan struct{} // the places for open calls and streams of tasks
	// The places for the two streams of the programs' connections, apart from slots, so that neither holds the other
	// up.
	outputs, inputs chan struct{}

	once sync.Once
	done chan struct{}
	why  error // set before done closes
}

// Connect opens the session on a connection that the caller accepted from the guest: the TLS handshake, with the host
// as its server, then HTTP/2 with the host as its client, and then hello. It closes conn if any of them fails.
func Connect(ctx context.Context, conn net.Conn, identity Identity) (*Session, error) {
	secured, err := identity.accept(ctx, conn)
	if err != nil {
		return nil, fmt.Errorf("sign the guest in: %w", err)
	}

	return openSession(ctx, conn, secured, "https")
}

// ConnectPlain opens the same session on a connection to another program of this computer, which holds the guest's
// connection and serves [Session.Relay] there. The connection has no TLS, so it has to be one that no other program
// can reach, such as an end of a socket pair. It says hello, and closes conn if that fails.
func ConnectPlain(ctx context.Context, conn net.Conn) (*Session, error) {
	return openSession(ctx, conn, conn, "http")
}

// openSession starts the session on secured, which ends by closing raw.
func openSession(ctx context.Context, raw, secured net.Conn, scheme string) (*Session, error) {
	session := new(Session)
	session.raw, session.scheme, session.done = raw, scheme, make(chan struct{})
	session.slots = make(chan struct{}, maxStreams)
	session.outputs = make(chan struct{}, maxConnections)
	session.inputs = make(chan struct{}, maxConnections)

	err := session.start(ctx, secured)
	if err != nil {
		session.end(err)

		return nil, fmt.Errorf("start the guest's session: %w", err)
	}

	return session, nil
}

// Done closes once the session has ended.
func (s *Session) Done() <-chan struct{} { return s.done }

// Err says why the session has ended, or nil.
func (s *Session) Err() error {
	select {
	case <-s.done:
		return s.why
	default:
		return nil
	}
}

// Close ends the session. It doesn't wait for the guest.
func (s *Session) Close() error {
	s.end(nil)

	return nil
}

func (s *Session) end(why error) {
	s.once.Do(func() {
		s.why = ErrSessionEnded
		if why != nil {
			s.why = fmt.Errorf("%w: %w", ErrSessionEnded, why)
		}

		close(s.done)
		// The raw connection, because a close of TLS would wait for a guest that doesn't read.
		_ = s.raw.Close()
	})
}

// start starts HTTP/2 with the host as its client on the accepted connection, and says hello.
func (s *Session) start(ctx context.Context, secured net.Conn) error {
	// A guest that doesn't read would hold the first bytes of HTTP/2.
	within, cancel := context.WithTimeout(ctx, helloLimit)
	defer cancel()

	stop := context.AfterFunc(within, func() { _ = s.raw.Close() })

	conn, err := startHTTP2(within, secured, s.scheme)
	if !stop() {
		err = errors.Join(context.Cause(within), err)
	}

	if err != nil {
		return quoted(err)
	}

	s.conn = conn

	conn.SetStateHook(func(conn *http.ClientConn) {
		lost := conn.Err()
		if lost != nil {
			go s.end(quoted(lost)) // The hook holds the connection's locks.
		}
	})

	s.sends = newTransport(s)

	api, err := NewClientWithResponses(s.scheme+"://guest", WithHTTPClient(doer{s.sends}))
	if err != nil {
		return fmt.Errorf("client: %w", err)
	}

	// Wrapped, so that no caller can get at the generated calls that read a stream whole.
	s.calls, s.API = api, struct{ API }{api}

	_, err = api.HelloWithResponse(ctx)
	if err != nil {
		return fmt.Errorf("hello: %w", err)
	}

	return nil
}

// doer hands the generated client's requests to the transport, without the redirects and cookies of a client.
type doer struct{ transport *transport }

// Do sends the request.
func (d doer) Do(request *http.Request) (*http.Response, error) {
	return d.transport.RoundTrip(request)
}

// startHTTP2 starts HTTP/2 on the one connection that's there. It dials nothing. With the scheme http, the
// connection has no TLS.
func startHTTP2(ctx context.Context, secured net.Conn, scheme string) (*http.ClientConn, error) {
	var protocols http.Protocols

	if scheme == "http" {
		protocols.SetUnencryptedHTTP2(true)
	} else {
		protocols.SetHTTP2(true)
	}

	accepted := make(chan net.Conn, 1)
	accepted <- secured

	// Silence doesn't end a session, so there's no ping: a paused guest is silent too.
	limits := new(http.HTTP2Config)
	limits.MaxReadFrameSize = maxFrameBytes
	limits.MaxReceiveBufferPerStream = streamWindow
	limits.MaxReceiveBufferPerConnection = connectionWindow

	dialer := new(http.Transport) //nolint:forbidigo // Faults can't start HTTP/2 after accept.
	dialer.Protocols, dialer.HTTP2 = &protocols, limits
	dialer.DisableCompression, dialer.MaxResponseHeaderBytes = true, maxHeaderBytes
	once := func(context.Context, string, string) (net.Conn, error) {
		select {
		case conn := <-accepted:
			return conn, nil
		default:
			return nil, errAgain
		}
	}
	// Each scheme uses one of the two.
	dialer.DialContext, dialer.DialTLSContext = once, once

	conn, err := dialer.NewClientConn(ctx, scheme, "guest:443")
	if err != nil {
		return nil, fmt.Errorf("start HTTP/2: %w", err)
	}

	return conn, nil
}

// abandon tells the guest that the host gave up on a call, so that a command which the host never hears of doesn't
// run. It doesn't wait.
func (s *Session) abandon(ctx context.Context, gaveUp bool, known route, request *http.Request) {
	if known.id == nil || !gaveUp || s.Err() != nil {
		return
	}

	callID := known.id(request)
	if !taskIDForm.MatchString(callID) {
		return
	}

	go func() {
		within, cancel := context.WithTimeout(context.WithoutCancel(ctx), briefLimit)
		defer cancel()

		_, _ = s.calls.CancelCallWithResponse(
			within,
			callID,
		) // Without an answer, there's nothing left to do.
	}()
}

// accept does the TLS handshake as the server. No byte of HTTP moves until each end has the other's certificate.
func (i Identity) accept(ctx context.Context, conn net.Conn) (*tls.Conn, error) {
	guest, err := x509.ParseCertificate(i.Guest)
	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("the guest's certificate: %w", err)
	}

	clients := x509.NewCertPool()
	clients.AddCert(guest)

	var config tls.Config

	config.MinVersion, config.SessionTicketsDisabled = tls.VersionTLS13, true
	config.Certificates, config.NextProtos = []tls.Certificate{i.Certificate}, []string{"h2"}
	config.ClientAuth, config.ClientCAs = tls.RequireAndVerifyClientCert, clients
	config.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 ||
			!bytes.Equal(state.PeerCertificates[0].Raw, i.Guest) {
			return errPeer
		}

		return nil
	}

	secured := tls.Server(conn, &config)

	ctx, cancel := context.WithTimeout(ctx, handshakeLimit)
	defer cancel()

	err = secured.HandshakeContext(ctx)

	// Go's defaults offer the hybrid key exchange but also accept classical ones.
	if state := secured.ConnectionState(); err == nil &&
		(state.NegotiatedProtocol != "h2" || state.CurveID != tls.X25519MLKEM768) {
		err = errPeer
	}

	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("TLS: %w", quoted(err))
	}

	return secured, nil
}
