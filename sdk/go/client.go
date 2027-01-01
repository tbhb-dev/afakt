// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sdk is the part of afakt's Go client that a person writes. The generated
// client of each group, such as sdk/go/workers, sends its requests through a [Client]:
//
//	server, err := sdk.New(sdk.Config{Socket: path, CheckPeer: sameUser})
//	client, err := workers.NewClientWithResponses(server.URL(), workers.WithHTTPClient(server))
//
// A client of an https address can bring its own [Config.TLS], and then keeps its
// connection.
//
// An answer that isn't a success comes back as an [*Error].
package sdk

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"go.tbhb.dev/afakt/sdk/go/common"
)

const (
	timeLimit = 10 * time.Second // For a request without a deadline of its own.
	maxAnswer = 16 << 20

	// A kept connection gets a ping after this much silence, and is closed without
	// an answer to it in time. So one that died without a word, as after a sleep,
	// is found within 15 seconds.
	pingAfter = 10 * time.Second
	pingLimit = 5 * time.Second
	idleLimit = 90 * time.Second // A kept connection without a request.
	http2     = "h2"             // The protocol's name in a TLS handshake.
)

var (
	// ErrConfig means that a [Config] can't make a client.
	ErrConfig = errors.New(
		"set Address, or an absolute Socket with CheckPeer, and TLS only for https",
	)
	// ErrUnreachable means that the request never left, because no connection opened.
	ErrUnreachable = errors.New("no afakt server takes the connection")
	// ErrUnknownResult means that a request that isn't a read left, and its answer
	// never came whole. The server may have done what it asks.
	ErrUnknownResult = errors.New(
		"the answer was lost, so the server may have done what the request asks",
	)
	// ErrCredentialsExpired means the client's certificate reached its expiry.
	ErrCredentialsExpired = errors.New("the client certificate has expired")
	// ErrStreamCredentialsExpired means the client certificate expired during output.
	ErrStreamCredentialsExpired = fmt.Errorf("the output stopped: %w", ErrCredentialsExpired)
	// ErrAnswerTooLarge means that an answer is over the size limit.
	ErrAnswerTooLarge = errors.New("the afakt server's answer is over the size limit")
)

var (
	errNoHTTP2     = errors.New("the server doesn't speak HTTP/2")
	errOtherServer = errors.New("the request names another server")
	errNoRequest   = errors.New("the request or its URL is missing")
)

// Config says where the server is, and limits its answers.
type Config struct {
	// Address is the server's base URL, such as http://127.0.0.1:8421.
	Address string
	// Socket is the absolute path of the server's Unix socket, in place of Address.
	Socket string
	// CheckPeer refuses a connection to a process that mustn't get requests, which can
	// hold a secret. afakt's own programs ask for the server to run as their user. A
	// Socket needs it.
	CheckPeer func(*net.UnixConn) error
	// TLS is for an https Address. With it, the client speaks only HTTP/2, and
	// keeps its connection for the next request.
	TLS *tls.Config //exhaustruct:optional
	// CredentialExpiry ends requests and streams when the client certificate expires.
	// Zero imposes no certificate deadline.
	CredentialExpiry time.Time //exhaustruct:optional
	// Timeout limits the wait for a response when the request has no context
	// deadline. Each read of upload bytes restarts the wait. Timeout also limits
	// each read from a streamed response. Zero is 10 seconds.
	// Set a context deadline to allow for up to 50 seconds of launch submission
	// work, including up to 35 seconds to load the model profile, or up to
	// 25 seconds for the server to read workload output from the store.
	Timeout time.Duration
	// MaxAnswer limits a buffered answer or a single stream read, in bytes.
	// Zero is 16 MiB.
	MaxAnswer int64
	// Agent is the value of the Afakt-Agent header, which says which agent runs the
	// program. Each request has it. Empty sends none. The client detects nothing.
	Agent string //exhaustruct:optional
}

// Client sends each request once, and follows no redirect. It repeats only a
// bodyless read whose answer was lost. Without [Config.TLS], each request has a
// connection of its own.
type Client struct {
	url     string
	timeout time.Duration
	size    int64
	through http.RoundTripper
	kept    bool      //exhaustruct:optional // The connection stays for the next request.
	agent   string    //exhaustruct:optional // [Config.Agent].
	expires time.Time //exhaustruct:optional
	origin  string    //exhaustruct:optional // The only host allowed to receive TLS requests.
}

// New returns a client for one server.
func New(config Config) (*Client, error) {
	client := &Client{
		url:     config.Address,
		timeout: config.Timeout,
		size:    config.MaxAnswer,
		through: nil,
		kept:    config.TLS != nil,
		agent:   config.Agent,
		expires: config.CredentialExpiry,
	}

	if client.timeout <= 0 {
		client.timeout = timeLimit
	}

	if client.size <= 0 {
		client.size = maxAnswer
	}

	switch {
	case !usable(config):
		return nil, fmt.Errorf("new client: %w", ErrConfig)
	case config.Socket != "":
		client.url = "http://afakt"
	}

	if config.TLS != nil {
		address, err := url.Parse(config.Address)
		if err != nil || address.Host == "" || address.User != nil {
			return nil, fmt.Errorf("new client: %w", ErrConfig)
		}

		client.origin = address.Host
	}

	client.through = transport(config.Socket, config.CheckPeer, config.TLS)

	return client, nil
}

// usable says whether a config names one server, in a way that a client can
// reach it.
func usable(config Config) bool {
	switch {
	case config.TLS != nil && !strings.HasPrefix(config.Address, "https://"):
		return false
	case config.Socket == "":
		return config.Address != ""
	default:
		return config.Address == "" && filepath.IsAbs(config.Socket) && config.CheckPeer != nil
	}
}

// CloseIdleConnections closes the kept connections that have no request on them.
// A request that's open on one finishes.
func (c *Client) CloseIdleConnections() {
	if through, ok := c.through.(interface{ CloseIdleConnections() }); ok {
		through.CloseIdleConnections()
	}
}

// transport opens a connection for each request without a config, so it never
// sends one again by itself. It has no proxy and follows no redirect. With a
// socket, check sees who answers before a byte is sent. With a config, it keeps
// an HTTP/2 connection, and [once] holds back what HTTP/2 would send again.
//
//nolint:forbidigo // sdk can't import the faults package, which has the client.
func transport(
	socket string, check func(*net.UnixConn) error, config *tls.Config,
) http.RoundTripper {
	through := new(http.Transport)
	through.DisableKeepAlives = true
	through.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if socket == "" {
			conn, err := new(net.Dialer).DialContext(ctx, network, address)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
			}

			return conn, nil
		}

		at := &net.UnixAddr{Name: socket, Net: "unix"}

		conn, err := new(net.Dialer).DialUnix(ctx, at.Net, nil, at)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
		}

		err = check(conn)
		if err != nil {
			_ = conn.Close()

			return nil, fmt.Errorf("%w: don't trust %q: %w", ErrUnreachable, socket, err)
		}

		return conn, nil
	}

	if config != nil {
		protocols := new(http.Protocols)
		protocols.SetHTTP2(true)

		ping := new(http.HTTP2Config)
		ping.SendPingTimeout, ping.PingTimeout = pingAfter, pingLimit
		ping.WriteByteTimeout = pingAfter

		through.DisableKeepAlives = false
		through.Protocols, through.HTTP2, through.IdleConnTimeout = protocols, ping, idleLimit
		through.DialTLSContext = handshake(config.Clone(), through.DialContext)
	}

	return through
}

type dial = func(ctx context.Context, network, address string) (net.Conn, error)

// handshake opens a connection and checks the server on it, before there's any
// request. So a server that fails the check is unreachable, and got nothing.
func handshake(config *tls.Config, open dial) dial {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		// The transport goes on to connect after a request has given up.
		ctx, cancel := context.WithTimeout(ctx, timeLimit)
		defer cancel()

		conn, err := open(ctx, network, address)
		if err != nil {
			return nil, err
		}

		// The transport adds no protocol to a connection that it didn't open
		// itself, and would speak HTTP/1.1 on one without.
		mine := config.Clone()
		mine.NextProtos = []string{http2}

		if mine.ServerName == "" {
			// An address that opened a connection splits.
			mine.ServerName, _, _ = net.SplitHostPort(address)
		}

		secured := tls.Client(conn, mine)

		err = secured.HandshakeContext(ctx)
		if err == nil && secured.ConnectionState().NegotiatedProtocol != http2 {
			err = errNoHTTP2
		}

		if err != nil {
			_ = conn.Close()

			return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
		}

		return secured, nil
	}
}

// once keeps HTTP/2 from sending a request again on a new connection, which it
// does for one that the server refused or left behind when it went away. It can't
// send a body twice without GetBody, and counts no body as one that it can.
func once(request *http.Request) {
	if request.Body == nil || request.Body == http.NoBody {
		request.Body = io.NopCloser(strings.NewReader(""))
	}

	request.GetBody = nil
}

// URL is the base URL for a generated client.
func (c *Client) URL() string { return c.url }

// Do sends a request, passing its body directly to the transport. Successful
// octet streams and JSON lines are read through Response.Body, which the
// caller must close. Use the generated method without a WithResponse suffix
// for a stream. Other answers are buffered.
func (c *Client) Do(request *http.Request) (*http.Response, error) {
	if request == nil || request.URL == nil {
		return nil, errNoRequest
	}

	if c.origin != "" && (request.URL.Scheme != "https" || request.URL.Host != c.origin ||
		request.Host != "" && request.Host != c.origin || request.URL.User != nil) {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, errOtherServer)
	}

	if expired(c.expires) {
		return nil, ErrCredentialsExpired
	}

	return c.send(request)
}

func (c *Client) send(request *http.Request) (*http.Response, error) {
	ctx, cancel := c.requestContext(request.Context())
	request = request.WithContext(ctx)
	c.name(request)

	hasBody := request.Body != nil && request.Body != http.NoBody
	stop := c.limitOpening(request, cancel, hasBody)
	read := request.Method == http.MethodGet || request.Method == http.MethodHead

	if c.kept && !read {
		once(request)
	}

	response, err := c.exchange(request, cancel)
	if read && !hasBody && again(ctx, err) {
		response, err = c.exchange(request, cancel)
	}

	stop()

	if err != nil {
		cancel(nil)

		return nil, c.requestError(ctx, read, err)
	}

	if _, streamed := response.Body.(*streamBody); !streamed {
		cancel(nil)
	}

	return response, nil
}

// name puts the agent's header on a request, which is the client's own copy. Its
// headers are still the caller's, who keeps them.
func (c *Client) name(request *http.Request) {
	if c.agent != "" {
		request.Header = request.Header.Clone()
		request.Header.Set(common.AgentHeader, c.agent)
	}
}

func (c *Client) limitOpening(
	request *http.Request, cancel context.CancelCauseFunc, hasBody bool,
) func() {
	if _, set := request.Context().Deadline(); set {
		return func() {}
	}

	timer := time.AfterFunc(c.timeout, func() { cancel(context.DeadlineExceeded) })

	if !hasBody {
		return func() { timer.Stop() }
	}

	body := &uploadBody{
		ReadCloser: request.Body,
		mu:         sync.Mutex{},
		timer:      timer,
		timeout:    c.timeout,
	}
	request.Body = body

	return body.stop
}

type uploadBody struct {
	io.ReadCloser

	mu      sync.Mutex
	timer   *time.Timer
	timeout time.Duration
}

func (b *uploadBody) Read(p []byte) (int, error) {
	count, err := b.ReadCloser.Read(p)
	if count > 0 {
		b.mu.Lock()
		// The transport can still be reading when an early response arrives.
		// Stop returns false if the timer has expired or Do already stopped it.
		if b.timer.Stop() {
			b.timer.Reset(b.timeout)
		}
		b.mu.Unlock()
	}

	return count, err
}

func (b *uploadBody) stop() {
	b.mu.Lock()
	b.timer.Stop()
	b.mu.Unlock()
}

// again says whether another try of a read can end differently.
func again(ctx context.Context, err error) bool {
	var refused *Error

	return err != nil && ctx.Err() == nil && !errors.Is(err, ErrUnreachable) &&
		!errors.Is(err, ErrAnswerTooLarge) && !errors.As(err, &refused)
}

func (c *Client) requestError(ctx context.Context, read bool, err error) error {
	if errors.Is(context.Cause(ctx), ErrCredentialsExpired) || expired(c.expires) {
		return ErrCredentialsExpired
	}

	var refused *Error

	if !read && !errors.Is(err, ErrUnreachable) && !errors.As(err, &refused) {
		return fmt.Errorf("%w: %w", ErrUnknownResult, err)
	}

	return err
}

// exchange sends a request once. Only a successful stream keeps its connection open.
func (c *Client) exchange(
	request *http.Request,
	cancel context.CancelCauseFunc,
) (*http.Response, error) {
	response, err := c.roundTrip(request)
	if err != nil {
		return nil, err
	}

	success := response.StatusCode >= http.StatusOK &&
		response.StatusCode < http.StatusMultipleChoices
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))

	if success && (mediaType == "application/octet-stream" || mediaType == "application/jsonl") {
		response.Body = &streamBody{
			body:    response.Body,
			cancel:  cancel,
			timeout: c.timeout,
			size:    c.size,
			expires: c.expires,
		}

		return response, nil
	}

	source := response.Body
	defer func() { _ = source.Close() }()

	body, err := io.ReadAll(io.LimitReader(source, c.size+1))
	if err != nil {
		return nil, cut(response, fmt.Errorf("read the answer: %w", err))
	}

	if int64(len(body)) > c.size {
		return nil, cut(response, ErrAnswerTooLarge)
	}

	if !success {
		return nil, problem(response, body)
	}

	response.Body = io.NopCloser(bytes.NewReader(body))

	return response, nil
}

func (c *Client) roundTrip(request *http.Request) (*http.Response, error) {
	response, err := c.through.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("send the request: %w", err)
	}

	// A server that refused the certificate has no answer for the command.
	if !c.expires.IsZero() && response.StatusCode == http.StatusUnauthorized {
		_ = response.Body.Close()

		refusal := new(Error)
		refusal.Status = response.StatusCode

		return nil, refusal
	}

	return response, nil
}

type streamBody struct {
	body    io.ReadCloser
	cancel  context.CancelCauseFunc
	timeout time.Duration
	size    int64
	expires time.Time
}

func (s *streamBody) Read(p []byte) (int, error) {
	timer := time.AfterFunc(s.timeout, func() { s.cancel(context.DeadlineExceeded) })
	defer timer.Stop()

	count, err := s.body.Read(p[:min(int64(len(p)), s.size)])
	if err != nil {
		s.cancel(nil)

		if expired(s.expires) {
			err = ErrStreamCredentialsExpired
		}
	}

	return count, err
}

func (s *streamBody) Close() error {
	s.cancel(nil)

	return s.body.Close()
}

// CutAnswerError is an answer whose status and headers arrived, and whose body didn't
// come whole. Its headers can name what the server made, such as a launch.
type CutAnswerError struct {
	Status int
	Header http.Header
	cause  error
}

func (e *CutAnswerError) Error() string { return e.cause.Error() }

// Unwrap returns why the body didn't come whole.
func (e *CutAnswerError) Unwrap() error { return e.cause }

func cut(response *http.Response, cause error) error {
	return &CutAnswerError{Status: response.StatusCode, Header: response.Header, cause: cause}
}

// Error is an answer of the server that isn't a success.
type Error struct {
	Status int
	// Problem is the RFC 9457 document of the answer. It's empty if the client can't
	// read the answer.
	Problem common.Error
	// Body is the answer's body, for what a problem of one operation adds.
	Body []byte
	// Header has the response headers, including Location when the server
	// may have started a launch without acknowledging it.
	Header http.Header
}

// Error returns the problem's code and text, without control characters, because a
// server's text must not control a terminal.
func (e *Error) Error() string {
	if e.Problem.Code == "" {
		return fmt.Sprintf(
			"the afakt server gave an answer with status %d that this client can't read",
			e.Status,
		)
	}

	return printable(e.Problem.Code) + ": " + printable(e.Problem.Detail)
}

func printable(text string) string {
	return strings.Join(strings.FieldsFunc(text, unicode.IsControl), " ")
}

func problem(response *http.Response, body []byte) *Error {
	var refused Error

	refused.Status, refused.Body, refused.Header = response.StatusCode, body, response.Header
	// What doesn't decode leaves the code empty, which Error says.
	_ = json.Unmarshal(body, &refused.Problem)

	return &refused
}
