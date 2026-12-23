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
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/httphead"
)

const crlf = "\r\n"

type connection struct {
	source *bufio.Reader
	out    *bufio.Writer
	link   port.ModelLink
}

// Serve answers the requests on one connection of an agent, one at a time, and
// then closes it. conn carries the bytes inside the encrypted session. Ending
// the context closes the connection.
//
// It sets no time limit of its own. Limits on an upload and on the start of an
// answer are the server's job.
func Serve(ctx context.Context, conn net.Conn, link port.ModelLink) {
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	ctx, gone := context.WithCancel(ctx)
	defer gone()

	// Reading all the time shows at once that the agent has gone away.
	source, sink := io.Pipe()
	defer func() { _ = source.Close() }()

	go func() {
		_, err := io.Copy(sink, conn)
		_ = sink.CloseWithError(err)

		gone()
	}()

	served := &connection{
		source: bufio.NewReader(source), out: bufio.NewWriter(conn), link: link,
	}
	for served.next(ctx) {
	}
}

// next serves one request and reports whether the connection can take another.
func (c *connection) next(ctx context.Context) bool {
	head, err := httphead.Read(c.source)
	if err != nil {
		c.refuseHead(err)

		return false
	}

	switch {
	case !strings.EqualFold(head.Host, Name) && !strings.EqualFold(head.Host, Name+":443"):
		c.refuse(head.Method, http.StatusBadRequest, "ambiguous-authority",
			"the request has to be for "+Name)
	case value(head, "Upgrade") != "":
		c.refuse(head.Method, http.StatusUpgradeRequired, "upgrade-refused",
			"upgrades aren't supported")
	default:
		return c.forward(ctx, head)
	}

	return false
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

	go func() {
		err := upload(sink, c.source, head)
		sent.Store(err == nil)
		// A closed pipe is the link's doing, and not a fault in the request.
		bad.Store(err != nil && !errors.Is(err, io.ErrClosedPipe))

		_ = sink.CloseWithError(err)
	}()

	response, err := c.link.Send(ctx, Name, message)
	if err != nil {
		c.refuseSend(head.Method, err, bad.Load())

		return false
	}

	defer func() { _ = response.Body.Close() }()

	// An answer that overtakes the upload leaves bytes that nobody is going to read.
	again := sent.Load() && !strings.EqualFold(value(head, "Connection"), "close")

	return c.answer(head.Method, response, again) && again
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
func (c *connection) answer(method string, response port.ModelResponse, again bool) bool {
	bodyless := method == http.MethodHead || response.Status == http.StatusNoContent ||
		response.Status == http.StatusNotModified
	chunked := !bodyless && http.Header(response.Header).Get("Content-Length") == ""

	c.answerHead(response, chunked, again)

	// A bufio.Writer keeps its first error, so Flush reports the writes above.
	if c.out.Flush() != nil || bodyless {
		return bodyless
	}

	body := flushing{to: c.out, out: c.out}
	chunks := httputil.NewChunkedWriter(c.out)

	if chunked {
		body.to = chunks
	}

	_, err := io.Copy(body, response.Body)
	if err != nil {
		return false
	}

	if chunked {
		_ = chunks.Close()
		_, _ = c.out.WriteString(crlf)
	}

	return c.out.Flush() == nil
}

func (c *connection) answerHead(response port.ModelResponse, chunked, again bool) {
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
