// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmupstream sends model requests to their provider over its own HTTP/1.1
// client, which keeps the order and case of the header lines. Connections are
// scoped to one workload, secret version and provider's host.
package llmupstream

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llm"
)

const (
	// pieceTimeout bounds gaps in an answer so the gateway can log a cut
	// upstream before the harness's own timeout cancels the request.
	pieceTimeout = 5 * time.Minute
	maxHeadBytes = 1 << 20
)

var (
	errRequest  = errors.New("request can't be written as HTTP/1.1")
	errHeadSize = errors.New("response head is too large")
	// Only the end of the connection ends such a body, so a cut one looks complete.
	errUnframed = errors.New("response body has no length and no chunks")
	errSwitched = errors.New("response changes the protocol")
)

// tls returns a pointer.
var _ error = (*tls.CertificateVerificationError)(nil)

// Dial opens the network connection to an address.
type Dial func(ctx context.Context, network, address string) (net.Conn, error)

// Client sends model requests to providers.
type Client struct {
	dial  Dial
	roots *x509.CertPool
	mu    sync.Mutex
	idle  map[llm.ModelScope]*idleConn
}

// New returns a client. A nil pool of roots means the system's.
func New(options Options) *Client {
	//nolint:exhaustruct_v5 // The mutex starts unlocked.
	return &Client{
		dial: options.Dial, roots: options.Roots, idle: make(map[llm.ModelScope]*idleConn),
	}
}

// source limits the size of a response head, and then the gaps in its body.
type source struct {
	conn   net.Conn
	budget int
	body   bool
}

func (s *source) Read(into []byte) (int, error) {
	if s.body {
		err := s.conn.SetReadDeadline(time.Now().Add(pieceTimeout))
		if err != nil {
			return 0, fmt.Errorf("wait for the next piece: %w", err)
		}

		return s.conn.Read(into) //nolint:wrapcheck // A reader's errors pass unchanged.
	}

	if s.budget <= 0 {
		return 0, errHeadSize
	}

	n, err := s.conn.Read(into[:min(len(into), s.budget)])
	s.budget -= n

	return n, err //nolint:wrapcheck // A reader's errors pass unchanged.
}

// Send writes the request and reads the head of the answer. It never sends a
// request twice, because the provider may have acted on the first one.
func (c *Client) Send(
	ctx context.Context, scope llm.ModelScope, request llm.ModelRequest,
) (llm.ModelResponse, io.ReadCloser, error) {
	var none llm.ModelResponse

	if scope.WorkloadID == "" || scope.Host == "" ||
		(scope.SecretID == "") != (scope.SecretVersion == 0) {
		return none, nil, errRequest
	}

	head, err := encodeHead(scope.Host, request)
	if err != nil {
		return none, nil, err
	}

	conn := c.take(ctx, scope)
	if conn != nil {
		response, answer, retry, err := c.exchange(ctx, scope, conn, head, request)
		if !retry {
			return response, answer, err
		}
	}

	conn, err = c.connect(ctx, scope.Host)
	if err != nil {
		return none, nil, err
	}

	response, answer, _, err := c.exchange(ctx, scope, conn, head, request)

	return response, answer, err
}

func (c *Client) connect(ctx context.Context, host string) (*connection, error) {
	raw, err := c.dial(ctx, "tcp", host+":443")
	if err != nil {
		return nil, fmt.Errorf("connect to the model provider: %w", err)
	}

	counted := &countedConn{Conn: raw, written: 0}
	//nolint:exhaustruct_v5 // Go's defaults, with the system roots.
	secured := tls.Client(counted, &tls.Config{
		ServerName: host,
		RootCAs:    c.roots,
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
	})

	err = secured.HandshakeContext(ctx)
	if err != nil {
		_ = raw.Close()

		// The text of this error quotes the certificate, so it ends here.
		if _, refused := errors.AsType[*tls.CertificateVerificationError](err); refused {
			err = llm.ErrModelCertificate
		}

		return nil, fmt.Errorf("handshake with the model provider: %w", err)
	}

	input := &source{conn: secured, budget: maxHeadBytes, body: false}

	return &connection{
		raw: counted, tls: secured, input: input, reader: bufio.NewReader(input),
	}, nil
}

func (c *Client) exchange(
	ctx context.Context, scope llm.ModelScope, conn *connection,
	head []byte, request llm.ModelRequest,
) (llm.ModelResponse, io.ReadCloser, bool, error) {
	var none llm.ModelResponse

	finish := conn.watch(ctx)

	before := conn.raw.written

	// Taking a pooled connection leaves a deadline from its idle probe.
	err := conn.raw.SetDeadline(time.Time{})
	if err == nil {
		_, err = (&net.Buffers{head, request.Body}).WriteTo(conn.tls)
	}

	if err != nil {
		finish()

		_ = conn.raw.Close()

		return none, nil, ctx.Err() == nil && conn.raw.written == before,
			fmt.Errorf("write the request: %w", errors.Join(ctx.Err(), err))
	}

	conn.input.budget, conn.input.body = maxHeadBytes, false

	//nolint:bodyclose // The returned body owns the connection.
	response, err := readHead(conn.reader, request.Method)
	conn.input.body = true

	if err != nil {
		finish()

		_ = conn.raw.Close()

		return none, nil, false, fmt.Errorf(
			"read the model provider: %w",
			errors.Join(ctx.Err(), err),
		)
	}

	answer := &body{Reader: response.Body, release: func(whole bool) {
		finish()

		if whole && !response.Close && ctx.Err() == nil && conn.reader.Buffered() == 0 {
			c.keep(scope, conn)
		} else {
			_ = conn.raw.Close()
		}
	}, whole: false}

	// Only the fields of this connection stay here, and Trailer, because no hop to
	// the harness carries trailers.
	for _, name := range []string{"Connection", "Keep-Alive", "Trailer"} {
		response.Header.Del(name)
	}

	return llm.ModelResponse{
		Status: response.StatusCode,
		Header: response.Header,
	}, answer, false, nil
}

func readHead(reader *bufio.Reader, method string) (*http.Response, error) {
	for {
		//nolint:exhaustruct_v5 // Only the method is read.
		response, err := http.ReadResponse(reader, &http.Request{Method: method})
		if err != nil {
			return nil, fmt.Errorf("read the response head: %w", err)
		}

		switch status := response.StatusCode; {
		case status == http.StatusSwitchingProtocols:
			return nil, errSwitched
		case status/100 == 1:
			continue
		case response.Body != http.NoBody && response.ContentLength < 0 && response.TransferEncoding == nil:
			return nil, errUnframed
		}

		return response, nil
	}
}

// encodeHead writes the request head. The value of Host, which is host, and the body's
// length are the client's own.
//
//nolint:cyclop // One switch decides what becomes of each header line.
func encodeHead(host string, request llm.ModelRequest) ([]byte, error) {
	if !token(request.Method) || !token(request.Target) || !strings.HasPrefix(request.Target, "/") {
		return nil, errRequest
	}

	var head bytes.Buffer

	fmt.Fprintf(&head, "%s %s HTTP/1.1\r\n", request.Method, request.Target)

	hosts, framed := 0, false

	for _, field := range request.Header {
		name := strings.ToLower(field.Name)

		switch {
		case !token(name) || strings.Contains(name, ":") || strings.ContainsAny(field.Value, "\r\n\x00"):
			return nil, errRequest
		case name == "host":
			hosts++

			fmt.Fprintf(&head, "%s: %s\r\n", field.Name, host)
		case framed && (name == "content-length" || name == "transfer-encoding"):
			return nil, errRequest
		case name == "content-length":
			framed = true

			fmt.Fprintf(&head, "%s: %d\r\n", field.Name, len(request.Body))
		case name == "transfer-encoding":
			// The length of the whole body takes the place of the chunks.
			framed = true

			fmt.Fprintf(&head, "Content-Length: %d\r\n", len(request.Body))
		default:
			fmt.Fprintf(&head, "%s: %s\r\n", field.Name, field.Value)
		}
	}

	if hosts != 1 || (len(request.Body) > 0 && !framed) {
		return nil, errRequest
	}

	head.WriteString("\r\n")

	return head.Bytes(), nil
}

// token reports whether text can stand in a line without splitting it.
func token(text string) bool {
	return text != "" && !strings.ContainsAny(text, " \t\r\n\x00")
}
