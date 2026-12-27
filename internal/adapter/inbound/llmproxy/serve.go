// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/support/httphead"
)

const (
	crlf = "\r\n"

	// headTimeout is how long a head may take from its first byte, and the TLS
	// handshake before the first one.
	headTimeout = 10 * time.Second
	// idleTimeout is how long a connection waits for its next request.
	idleTimeout = time.Minute
	// stallTimeout is how long one write waits for an agent to read.
	stallTimeout = 5 * time.Minute
)

var errHeadTimeout = errors.New("the request head took too long")

// Link carries a model request from a supervisor to the server.
type Link interface {
	// Send streams message, the harness's request as message/http, and returns
	// the head of the server's answer and its body, which the caller closes. Host is
	// the name that the harness connected to. Ending the context ends the request, the
	// answer included. Send or a read of the body can return an error matching
	// [llm.ErrModelServerHung] if the connection stops responding. The server
	// might already have received the request.
	Send(
		ctx context.Context, host string, message io.Reader,
	) (llm.ModelResponse, io.ReadCloser, error)
}

type connection struct {
	source *bufio.Reader
	sink   *io.PipeWriter // what fills source
	out    *bufio.Writer
	link   Link
	copies *sync.WaitGroup
	name   string
	local  bool
}

// Serve answers the requests on one connection of an agent, one at a time, and
// then closes it. conn carries the bytes inside the encrypted session. Ending
// the context closes the connection.
//
// It limits the wait for a request, its head, and each write of an answer.
// Limits on an upload and on the start of an answer are the server's job.
func Serve(ctx context.Context, conn net.Conn, link Link) {
	serveConn(ctx, conn, network.ModelName, link, false)
}

func serveConn(
	ctx context.Context, conn net.Conn, name string, link Link, local bool,
) {
	var copies sync.WaitGroup

	defer copies.Wait() // once everything that they read and write is closed
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	ctx, gone := context.WithCancel(ctx)
	defer gone()

	// Reading all the time shows at once that the agent has gone away.
	source, sink := io.Pipe()
	defer func() { _ = source.Close() }()

	copies.Go(func() {
		_, err := io.Copy(sink, conn)
		_ = sink.CloseWithError(err)

		gone()
	})

	served := &connection{
		source: bufio.NewReader(source), sink: sink,
		out: bufio.NewWriter(stalling{conn}), link: link, copies: &copies,
		name: name, local: local,
	}
	for served.next(ctx) {
	}
}

// next serves one request and reports whether the connection can take another.
func (c *connection) next(ctx context.Context) bool {
	head, err := c.head()
	if err != nil {
		c.refuseHead(err)

		return false
	}

	switch {
	case !strings.EqualFold(head.Host, c.name) && !strings.EqualFold(head.Host, c.name+":443"):
		c.refuse(head.Method, http.StatusBadRequest, "ambiguous-authority",
			"the request has to be for "+c.name)
	case value(head, "Upgrade") != "":
		c.refuse(head.Method, http.StatusUpgradeRequired, "upgrade-refused",
			"upgrades aren't supported")
	case c.local:
		return c.answerToken(head)
	default:
		return c.forward(ctx, head)
	}

	return false
}

// head waits for the next request and reads its head, each within its limit.
//
//nolint:wrapcheck // refuseHead compares the errors.
func (c *connection) head() (httphead.Head, error) {
	idle := time.AfterFunc(idleTimeout, func() { _ = c.sink.Close() })
	_, err := c.source.Peek(1)

	idle.Stop()

	if err != nil {
		return httphead.Head{}, err
	}

	slow := time.AfterFunc(headTimeout, func() { _ = c.sink.CloseWithError(errHeadTimeout) })
	defer slow.Stop()

	return httphead.Read(c.source)
}

func (c *connection) forward(ctx context.Context, head httphead.Head) bool {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if head.Length != 0 && strings.EqualFold(value(head, "Expect"), "100-continue") {
		// A failed write stays in c.out, and fails the answer too.
		_, _ = c.out.WriteString("HTTP/1.1 100 Continue" + crlf + crlf)
		_ = c.out.Flush()
	}

	var sent, bad atomic.Bool

	message, sink := io.Pipe()
	defer func() { _ = message.Close() }()

	c.copies.Go(func() {
		err := upload(sink, c.source, head)
		sent.Store(err == nil)
		// A closed pipe is the link's doing, and not a fault in the request.
		bad.Store(err != nil && !errors.Is(err, io.ErrClosedPipe))

		_ = sink.CloseWithError(err)
	})

	response, body, err := c.link.Send(ctx, network.ModelName, message)
	if err != nil {
		c.refuseSend(head.Method, err, bad.Load())

		return false
	}

	defer func() { _ = body.Close() }()

	// An answer that overtakes the upload leaves bytes that nobody is going to read.
	again := sent.Load() && !strings.EqualFold(value(head, "Connection"), "close")

	return c.answer(head.Method, response, body, again) && again
}

// upload writes the request for the server: the head as it came, without the
// fields about this connection, and then the body.
//
//nolint:wrapcheck // An error here only cuts the request off.
func upload(sink io.Writer, source *bufio.Reader, head httphead.Head) error {
	var start strings.Builder

	start.WriteString(head.Method + " " + head.Target + " HTTP/1.1" + crlf)

	for _, field := range head.Fields {
		switch strings.ToLower(field.Name) {
		case "connection", "expect", "keep-alive", "proxy-connection", "te", "upgrade":
		default:
			start.WriteString(field.Line + crlf)
		}
	}

	_, err := io.WriteString(sink, start.String()+crlf)

	switch {
	case err != nil:
	case head.Length == httphead.Chunked:
		err = uploadChunks(sink, source)
	default:
		_, err = io.CopyN(sink, source, head.Length)
	}

	return err
}

// uploadChunks writes new chunks, so the server never sees framing that the
// agent wrote.
//
//nolint:wrapcheck // An error here only cuts the request off.
func uploadChunks(sink io.Writer, source *bufio.Reader) error {
	chunks := httputil.NewChunkedWriter(sink)

	_, err := io.Copy(chunks, httputil.NewChunkedReader(source))
	if err != nil {
		return err
	}

	end := make([]byte, len(crlf))

	_, err = io.ReadFull(source, end)
	if err != nil || string(end) != crlf {
		return fmt.Errorf("%w: trailers", httphead.ErrInvalid)
	}

	_ = chunks.Close() // A failed write makes the next one fail too.
	_, err = io.WriteString(sink, crlf)

	return err
}

// answer passes the server's answer on, each piece as it arrives. An answer that
// breaks off gets no last chunk, so it never looks complete.
func (c *connection) answer(
	method string, response llm.ModelResponse, body io.Reader, again bool,
) bool {
	bodyless := method == http.MethodHead || response.Status == http.StatusNoContent ||
		response.Status == http.StatusNotModified
	chunked := !bodyless && http.Header(response.Header).Get("Content-Length") == ""

	c.answerHead(response, chunked, again)

	// A bufio.Writer keeps its first error, so Flush reports the writes above.
	if c.out.Flush() != nil || bodyless {
		return bodyless
	}

	pieces := flushing{to: c.out, out: c.out}
	chunks := httputil.NewChunkedWriter(c.out)

	if chunked {
		pieces.to = chunks
	}

	_, err := io.Copy(pieces, body)
	if err != nil {
		return false
	}

	if chunked {
		_ = chunks.Close()
		_, _ = c.out.WriteString(crlf)
	}

	return c.out.Flush() == nil
}

func (c *connection) answerHead(response llm.ModelResponse, chunked, again bool) {
	_, _ = fmt.Fprintf(c.out, "HTTP/1.1 %d %s\r\n", response.Status,
		http.StatusText(response.Status))
	_ = http.Header(response.Header).WriteSubset(c.out, map[string]bool{
		"Connection": true, "Keep-Alive": true, "Transfer-Encoding": true, "Upgrade": true,
	})

	if chunked {
		_, _ = c.out.WriteString("Transfer-Encoding: chunked" + crlf)
	}

	if !again {
		_, _ = c.out.WriteString("Connection: close" + crlf)
	}

	_, _ = c.out.WriteString(crlf)
}

// stalling gives up on a write that the agent doesn't read.
type stalling struct{ net.Conn }

//nolint:wrapcheck // A connection passes its errors through.
func (s stalling) Write(data []byte) (int, error) {
	_ = s.SetWriteDeadline(time.Now().Add(stallTimeout))
	// TLS can write while it reads, so no deadline stays behind.
	defer func() { _ = s.SetWriteDeadline(time.Time{}) }()

	return s.Conn.Write(data)
}

// flushing sends each piece on at once.
type flushing struct {
	to  io.Writer
	out *bufio.Writer
}

// Write passes an error on unchanged, as a writer does.
//
//nolint:wrapcheck // io.Copy compares it.
func (f flushing) Write(piece []byte) (int, error) {
	count, err := f.to.Write(piece)
	if err == nil {
		err = f.out.Flush()
	}

	return count, err
}

// value returns the value of the first field called name, in any case.
func value(head httphead.Head, name string) string {
	for _, field := range head.Fields {
		if strings.EqualFold(field.Name, name) {
			return field.Value
		}
	}

	return ""
}
