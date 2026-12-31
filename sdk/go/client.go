// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sdk is the part of afakt's Go client that a person writes. The generated
// client of each group, such as sdk/go/workers, sends its requests through a [Client]:
//
//	server, err := sdk.New(sdk.Config{Socket: path, CheckPeer: sameUser})
//	client, err := workers.NewClientWithResponses(server.URL(), workers.WithHTTPClient(server))
//
// An answer that isn't a success comes back as an [*Error].
package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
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
)

var (
	// ErrConfig means that a [Config] can't make a client.
	ErrConfig = errors.New("set Address, or an absolute Socket with CheckPeer")
	// ErrUnreachable means that the request never left, because no connection opened.
	ErrUnreachable = errors.New("no afakt server takes the connection")
	// ErrUnknownResult means that a request that isn't a read left, and its answer
	// never came whole. The server may have done what it asks.
	ErrUnknownResult = errors.New(
		"the answer was lost, so the server may have done what the request asks",
	)
	// ErrAnswerTooLarge means that an answer is over the size limit.
	ErrAnswerTooLarge = errors.New("the afakt server's answer is over the size limit")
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
}

// Client sends each request once, over a connection of its own, and follows no
// redirect. It repeats only a bodyless read whose answer was lost.
type Client struct {
	url     string
	timeout time.Duration
	size    int64
	through http.RoundTripper
}

// New returns a client for one server.
func New(config Config) (*Client, error) {
	client := &Client{
		url:     config.Address,
		timeout: config.Timeout,
		size:    config.MaxAnswer,
		through: nil,
	}

	if client.timeout <= 0 {
		client.timeout = timeLimit
	}

	if client.size <= 0 {
		client.size = maxAnswer
	}

	switch {
	case config.Socket == "" && config.Address != "":
	case config.Address == "" && filepath.IsAbs(config.Socket) && config.CheckPeer != nil:
		client.url = "http://afakt"
	default:
		return nil, fmt.Errorf("new client: %w", ErrConfig)
	}

	client.through = transport(config.Socket, config.CheckPeer)

	return client, nil
}

// transport opens a connection for each request, so it never sends one again by itself. It has no proxy and
// follows no redirect. With a socket, check sees who answers before a byte is sent.
//
//nolint:forbidigo // sdk can't import the faults package, which has the client.
func transport(socket string, check func(*net.UnixConn) error) http.RoundTripper {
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

	return through
}

// URL is the base URL for a generated client.
func (c *Client) URL() string { return c.url }

// Do sends a request, passing its body directly to the transport. Successful
// octet streams and JSON lines are read through Response.Body, which the
// caller must close. Use the generated method without a WithResponse suffix
// for a stream. Other answers are buffered.
func (c *Client) Do(request *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(request.Context())
	request = request.WithContext(ctx)

	hasBody := request.Body != nil && request.Body != http.NoBody
	stop := c.limitOpening(request, cancel, hasBody)
	read := request.Method == http.MethodGet || request.Method == http.MethodHead

	response, err := c.exchange(request, cancel)
	if read && !hasBody && again(ctx, err) {
		response, err = c.exchange(request, cancel)
	}

	stop()

	if err != nil {
		cancel(nil)

		return nil, requestError(read, err)
	}

	if _, streamed := response.Body.(*streamBody); !streamed {
		cancel(nil)
	}

	return response, nil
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

func requestError(read bool, err error) error {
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
	response, err := c.through.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("send the request: %w", err)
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

type streamBody struct {
	body    io.ReadCloser
	cancel  context.CancelCauseFunc
	timeout time.Duration
	size    int64
}

func (s *streamBody) Read(p []byte) (int, error) {
	timer := time.AfterFunc(s.timeout, func() { s.cancel(context.DeadlineExceeded) })
	defer timer.Stop()

	count, err := s.body.Read(p[:min(int64(len(p)), s.size)])
	if err != nil {
		s.cancel(nil)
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
