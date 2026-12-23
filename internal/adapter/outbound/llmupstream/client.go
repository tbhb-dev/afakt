// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmupstream sends model requests to Anthropic over its own HTTP/1.1
// client, which keeps the order and case of the header lines. Each request has
// its own connection.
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
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	host = "api.anthropic.com"

	// headerTimeout runs from the start of a request to the head of its answer.
	headerTimeout = 10 * time.Minute
	// pieceTimeout is the longest gap between two pieces of an answer.
	pieceTimeout = 5 * time.Minute
	maxHeadBytes = 1 << 20
)

var (
	errRequest  = errors.New("request can't be written as HTTP/1.1")
	errHeadSize = errors.New("response head is too large")
	// Only the end of the connection ends such a body, so a cut one looks complete.
	errUnframed = errors.New("response body has no length and no chunks")
)

// Dial opens the network connection to an address.
type Dial func(ctx context.Context, network, address string) (net.Conn, error)

// Client sends model requests to Anthropic.
type Client struct {
	dial  Dial
	roots *x509.CertPool
}

// New returns a client. A nil pool of roots means the system's.
func New(dial Dial, roots *x509.CertPool) *Client {
	return &Client{dial: dial, roots: roots}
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
func (c *Client) Send(ctx context.Context, request port.ModelRequest) (port.ModelResponse, error) {
	var none port.ModelResponse

	head, err := encodeHead(request)
	if err != nil {
		return none, err
	}

	deadline := time.Now().Add(headerTimeout)

	dialing, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	raw, err := c.dial(dialing, "tcp", host+":443")
	if err != nil {
		return none, fmt.Errorf("connect to the model provider: %w", err)
	}

	// Closing the network connection fails every blocked call on it. A TLS
	// goodbye first could itself block behind a stalled write.
	context.AfterFunc(ctx, func() { _ = raw.Close() })

	//nolint:bodyclose // The connection closes instead.
	response, err := c.exchange(ctx, raw, deadline, head, request)
	if err != nil {
		_ = raw.Close()

		return none, fmt.Errorf("send to the model provider: %w", errors.Join(ctx.Err(), err))
	}

	// Closing the [http.Response] body would read a stream to its end.
	answer := struct {
		io.Reader
		io.Closer
	}{response.Body, raw}

	header := filter(response.Header)

	return port.ModelResponse{Status: response.StatusCode, Header: header, Body: answer}, nil
}

func (c *Client) exchange(
	ctx context.Context, raw net.Conn, deadline time.Time, head []byte, request port.ModelRequest,
) (*http.Response, error) {
	//nolint:exhaustruct_v5 // Go's defaults, with the system roots.
	secured := tls.Client(raw, &tls.Config{
		ServerName: host,
		RootCAs:    c.roots,
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
	})

	err := errors.Join(raw.SetDeadline(deadline), secured.HandshakeContext(ctx))
	if err == nil {
		_, err = (&net.Buffers{head, request.Body}).WriteTo(secured)
	}

	if err != nil {
		return nil, fmt.Errorf("write the request: %w", err)
	}

	answer := &source{conn: secured, budget: maxHeadBytes, body: false}
	response, err := readHead(bufio.NewReader(answer), request.Method)
	answer.body = true

	return response, err
}

func readHead(reader *bufio.Reader, method string) (*http.Response, error) {
	for {
		//nolint:exhaustruct_v5 // Only the method is read.
		response, err := http.ReadResponse(reader, &http.Request{Method: method})
		if err != nil {
			return nil, fmt.Errorf("read the response head: %w", err)
		}

		status := response.StatusCode

		switch {
		case status == http.StatusSwitchingProtocols || status/100 == 3:
			return nil, port.ErrModelRedirect
		case status/100 == 1:
			continue
		case response.Body != http.NoBody && response.ContentLength < 0 && response.TransferEncoding == nil:
			return nil, errUnframed
		}

		return response, nil
	}
}

// filter drops cookies and the fields of this connection alone. Trailers stay
// behind in the [http.Response].
func filter(header http.Header) http.Header {
	for _, name := range []string{"Set-Cookie", "Connection", "Keep-Alive"} {
		header.Del(name)
	}

	return header
}

// encodeHead writes the request head. Host and the body's length are the
// client's own, and no Afakt field leaves.
//
//nolint:cyclop // One switch decides what becomes of each header line.
func encodeHead(request port.ModelRequest) ([]byte, error) {
	if !token(request.Method) || !token(request.Target) || !strings.HasPrefix(request.Target, "/") {
		return nil, errRequest
	}

	var head bytes.Buffer

	fmt.Fprintf(&head, "%s %s HTTP/1.1\r\nHost: %s\r\n", request.Method, request.Target, host)

	// The first framing line gives its place to the length of the whole body.
	length := fmt.Sprintf("Content-Length: %d\r\n", len(request.Body))

	for _, field := range request.Header {
		name := strings.ToLower(field.Name)

		switch {
		case !token(name) || strings.Contains(name, ":") || strings.ContainsAny(field.Value, "\r\n\x00"):
			return nil, errRequest
		case name == "host" || strings.HasPrefix(name, "afakt-"):
		case name == "content-length" || name == "transfer-encoding":
			head.WriteString(length)
			length = ""
		default:
			fmt.Fprintf(&head, "%s: %s\r\n", field.Name, field.Value)
		}
	}

	if len(request.Body) > 0 {
		head.WriteString(length)
	}

	head.WriteString("\r\n")

	return head.Bytes(), nil
}

// token reports whether text can stand in a line without splitting it.
func token(text string) bool {
	return text != "" && !strings.ContainsAny(text, " \t\r\n\x00")
}
