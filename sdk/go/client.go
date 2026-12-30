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
	"net"
	"net/http"
	"path/filepath"
	"strings"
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
	// Timeout limits a request whose context has no deadline. Zero is 10 seconds.
	Timeout time.Duration
	// MaxAnswer is the size limit of an answer in bytes. Zero is 16 MiB.
	MaxAnswer int64
}

// Client sends each request once, over a connection of its own, and follows no
// redirect. It repeats only a read whose answer was lost.
type Client struct {
	url       string
	timeout   time.Duration
	size      int64
	transport *http.Transport //nolint:forbidigo // Do limits each request, and faults is internal.
}

// New returns a client for one server.
func New(config Config) (*Client, error) {
	client := &Client{
		url:     config.Address,
		timeout: config.Timeout,
		size:    config.MaxAnswer,
		transport: &http.Transport{ //nolint:exhaustruct_v5,forbidigo // Do limits each request, and faults is internal.
			DisableKeepAlives: true, // So the transport never sends a request again.
		},
	}

	if client.timeout <= 0 {
		client.timeout = timeLimit
	}

	if client.size <= 0 {
		client.size = maxAnswer
	}

	switch {
	case config.Socket == "" && config.Address != "":
		client.transport.DialContext = dial
	case config.Address == "" && filepath.IsAbs(config.Socket) && config.CheckPeer != nil:
		client.url = "http://afakt"
		client.transport.DialContext = dialSocket(config.Socket, config.CheckPeer)
	default:
		return nil, fmt.Errorf("new client: %w", ErrConfig)
	}

	return client, nil
}

// URL is the base URL for a generated client.
func (c *Client) URL() string { return c.url }

// Do sends a request of a generated client, and reads the whole answer.
func (c *Client) Do(request *http.Request) (*http.Response, error) {
	request, cancel := c.limit(request)
	defer cancel()

	read := request.Method == http.MethodGet || request.Method == http.MethodHead

	response, body, err := c.exchange(request)
	if read && again(request.Context(), err) {
		response, body, err = c.exchange(request)
	}

	switch {
	case err != nil && !read && !errors.Is(err, ErrUnreachable):
		return nil, fmt.Errorf("%w: %w", ErrUnknownResult, err)
	case err != nil:
		return nil, err
	case response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices:
		return nil, problem(response.StatusCode, body)
	}

	response.Body = io.NopCloser(bytes.NewReader(body))

	return response, nil
}

// limit gives a request without a deadline the client's.
func (c *Client) limit(request *http.Request) (*http.Request, context.CancelFunc) {
	if _, set := request.Context().Deadline(); set {
		return request, func() {}
	}

	ctx, cancel := context.WithTimeout(request.Context(), c.timeout)

	return request.WithContext(ctx), cancel
}

// again says whether another try of a read can end differently.
func again(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() == nil && !errors.Is(err, ErrUnreachable) &&
		!errors.Is(err, ErrAnswerTooLarge)
}

// exchange sends a request once, and returns its answer with the body.
func (c *Client) exchange(request *http.Request) (*http.Response, []byte, error) {
	response, err := c.transport.RoundTrip(request)
	if err != nil {
		return nil, nil, fmt.Errorf("send the request: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(response.Body, c.size+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read the answer: %w", err)
	}

	if int64(len(body)) > c.size {
		return nil, nil, ErrAnswerTooLarge
	}

	return response, body, nil
}

//nolint:forbidigo // The request's context limits the dial.
func dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := new(net.Dialer).DialContext(ctx, network, address)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}

	return conn, nil
}

// dialSocket connects to the socket, and checks who answers before a byte is sent.
func dialSocket(
	path string, check func(*net.UnixConn) error,
) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		//nolint:forbidigo // The request's context limits the dial.
		conn, err := new(
			net.Dialer,
		).DialUnix(ctx, "unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
		}

		err = check(conn)
		if err != nil {
			_ = conn.Close()

			return nil, fmt.Errorf("%w: don't trust %q: %w", ErrUnreachable, path, err)
		}

		return conn, nil
	}
}

// Error is an answer of the server that isn't a success.
type Error struct {
	Status int
	// Problem is the RFC 9457 document of the answer. It's empty if the client can't
	// read the answer.
	Problem common.Error
	// Body is the answer's body, for what a problem of one operation adds.
	Body []byte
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

func problem(status int, body []byte) *Error {
	var refused Error

	refused.Status, refused.Body = status, body
	// What doesn't decode leaves the code empty, which Error says.
	_ = json.Unmarshal(body, &refused.Problem)

	return &refused
}
