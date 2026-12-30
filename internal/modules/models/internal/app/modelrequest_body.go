// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bufio"
	"errors"
	"io"
	"net/http"
	"net/http/httputil"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/httphead"
)

const (
	bodyLimit = 32 << 20
	// firstBuffer is the first size of the buffer for a body that comes in chunks.
	firstBuffer = 32 << 10
)

// Rebuild reads a harness's request, sent as message/http, and returns the one
// for the provider. In each Authorization line with the harness's placeholder, the
// token takes its place. With an account ID, each ChatGPT-Account-ID line of such a
// request gets it, and a request without that line gets one. A request without the
// placeholder goes on without either, and Rebuild then never calls credential. All
// else stays as it is, but for the lines about the harness's own connection. The
// client that sends the request writes the value of Host and the body's length.
//
// Before Rebuild allocates memory for the body, it asks reserve for that many bytes.
// A negative number gives some back, and never fails. The caller gives back what's
// left at the end, also after an error.
//
// Every error is a [*RefusalError], or one from credential or reserve. Rebuild sets no
// time limit, so the caller puts a read deadline on source, and finds its error in the
// refusal.
func Rebuild(
	source io.Reader, credential func() (Credential, error), reserve func(int64) error,
) (models.ModelRequest, error) {
	var none models.ModelRequest

	reader := bufio.NewReader(source)

	head, err := httphead.Read(reader)

	switch {
	case errors.Is(err, httphead.ErrTooLarge):
		return none, refusal(http.StatusRequestHeaderFieldsTooLarge, "head-too-large",
			"the request's head is too large", err)
	case err != nil:
		return none, invalidRequest(err)
	}

	header, err := swapPlaceholder(endToEnd(head.Fields), credential)
	if err != nil {
		return none, err
	}

	body, err := readBody(reader, head.Length, reserve)
	if err != nil {
		return none, err
	}

	return models.ModelRequest{
		Method: head.Method, Target: head.Target, Header: header, Body: body,
	}, nil
}

// endToEnd leaves out the fields that are about one connection. A server that obeyed
// Connection could drop a line that it names, such as the body's length.
func endToEnd(fields []httphead.Field) []models.HeaderField {
	header := make([]models.HeaderField, 0, len(fields))

	for _, field := range fields {
		switch strings.ToLower(field.Name) {
		case "connection", "upgrade":
		default:
			header = append(header, models.HeaderField{Name: field.Name, Value: field.Value})
		}
	}

	return header
}

// readBody reads the body to its end, which also has to be the end of source.
func readBody(source *bufio.Reader, length int64, reserve func(int64) error) ([]byte, error) {
	read, end := readSized, ""
	if length == httphead.Chunked {
		// The reader stops before the empty line, where trailers would be.
		read, end = readChunks, "\r\n"
	}

	body, err := read(source, length, reserve)
	if err != nil {
		return nil, err
	}

	rest, err := io.ReadAll(io.LimitReader(source, int64(len(end))+1))
	if err != nil || string(rest) != end {
		return nil, invalidRequest(err)
	}

	return body, nil
}

func readSized(source io.Reader, length int64, reserve func(int64) error) ([]byte, error) {
	if length > bodyLimit {
		return nil, tooLarge()
	}

	err := reserve(length)
	if err != nil {
		return nil, err
	}

	body := make([]byte, length)

	_, err = io.ReadFull(source, body)
	if err != nil {
		return nil, invalidRequest(err)
	}

	return body, nil
}

// readChunks doubles its buffer when it's full, up to the limit.
func readChunks(source io.Reader, _ int64, reserve func(int64) error) ([]byte, error) {
	var body []byte

	chunks := httputil.NewChunkedReader(source)

	for size := int64(firstBuffer); ; size *= 2 {
		if len(body) > bodyLimit {
			return nil, tooLarge()
		}

		if size == bodyLimit {
			size++ // The last byte shows that a body is too large.
		}

		// Both buffers exist until the copy is done.
		err := reserve(size)
		if err != nil {
			return nil, err
		}

		grown := make([]byte, size)
		used, old := copy(grown, body), int64(len(body))
		body = grown
		_ = reserve(-old) // Giving back never fails.

		for used < len(body) {
			n, err := chunks.Read(body[used:])
			used += n

			if err == io.EOF {
				return body[:used], nil
			}

			if err != nil {
				return nil, invalidRequest(err)
			}
		}
	}
}

func invalidRequest(cause error) error {
	return refusal(http.StatusBadRequest, "invalid-request", "the request can't be read", cause)
}

func tooLarge() error {
	return refusal(http.StatusRequestEntityTooLarge, "request-too-large",
		"the request's body is over 32 MiB", nil)
}
