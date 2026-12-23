// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"bufio"
	"errors"
	"io"
	"net/http"
	"net/http/httputil"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/httphead"
)

const bodyLimit = 32 << 20

// Rebuild reads a harness's request, sent as message/http, and returns the one
// for the provider, with token in place of the harness's credential. The header
// lines keep their order and case. The client that sends the request writes Host
// and the body's length.
//
// Every error is a [*RefusalError]. Rebuild sets no time limit, so the caller puts a
// read deadline on source, and finds its error in the refusal.
func Rebuild(source io.Reader, token string) (port.ModelRequest, error) {
	var none port.ModelRequest

	reader := bufio.NewReader(source)

	head, err := httphead.Read(reader)

	switch {
	case errors.Is(err, httphead.ErrTooLarge):
		return none, refusal(http.StatusRequestHeaderFieldsTooLarge, "head-too-large",
			"the request's head is too large", err)
	case err != nil:
		return none, invalidRequest(err)
	case !allowed(head.Method, head.Target):
		return none, refusal(http.StatusNotFound, "route-not-allowed",
			"this route isn't allowed", nil)
	}

	header, err := swapCredential(endToEnd(head.Fields), token)
	if err != nil {
		return none, err
	}

	body, err := readBody(reader, head.Length)
	if err != nil {
		return none, err
	}

	return port.ModelRequest{
		Method: head.Method, Target: head.Target, Header: header, Body: body,
	}, nil
}

// endToEnd leaves out Host, which the client writes, afakt's own fields, and the
// fields that are about one connection. A server that obeyed Connection could
// drop a line that it names, such as the body's length.
func endToEnd(fields []httphead.Field) []port.HeaderField {
	header := make([]port.HeaderField, 0, len(fields))

	for _, field := range fields {
		switch name := strings.ToLower(field.Name); {
		case name == "host" || name == "connection" || name == "upgrade":
		case strings.HasPrefix(name, "afakt-"):
		default:
			header = append(header, port.HeaderField{Name: field.Name, Value: field.Value})
		}
	}

	return header
}

// readBody reads the body to its end, which also has to be the end of source.
func readBody(source *bufio.Reader, length int64) ([]byte, error) {
	if length > bodyLimit {
		return nil, tooLarge()
	}

	framed, end := io.LimitReader(source, length), ""
	if length == httphead.Chunked {
		// The reader stops before the empty line, where trailers would be.
		framed, end = httputil.NewChunkedReader(source), "\r\n"
	}

	body, err := io.ReadAll(io.LimitReader(framed, bodyLimit+1))

	switch {
	case err != nil:
		return nil, invalidRequest(err)
	case len(body) > bodyLimit:
		return nil, tooLarge()
	case int64(len(body)) < length:
		return nil, invalidRequest(io.ErrUnexpectedEOF)
	}

	rest, err := io.ReadAll(io.LimitReader(source, int64(len(end))+1))
	if err != nil || string(rest) != end {
		return nil, invalidRequest(err)
	}

	return body, nil
}

func invalidRequest(cause error) error {
	return refusal(http.StatusBadRequest, "invalid-request", "the request can't be read", cause)
}

func tooLarge() error {
	return refusal(http.StatusRequestEntityTooLarge, "request-too-large",
		"the request's body is over 32 MiB", nil)
}
