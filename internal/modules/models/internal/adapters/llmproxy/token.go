// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models/internal/httphead"
)

const (
	tokenBodyLimit = 64 << 10
	tokenResponse  = `{"access_token":"` + Placeholder + `","expires_in":3600,"token_type":"Bearer"}`
)

var (
	errBodyTimeout  = errors.New("the request body took too long")
	errBodyTooLarge = errors.New("the request body is over 64 KiB")
)

// ServeToken answers token requests locally on conn for name without a model link.
func ServeToken(ctx context.Context, conn net.Conn, name string) {
	serveConn(ctx, conn, name, nil, true)
}

func (c *connection) answerToken(head httphead.Head) bool {
	if head.Method != http.MethodPost || head.Target != "/token" {
		c.refuse(head.Method, http.StatusNotFound, "route-not-allowed",
			"this route isn't allowed on "+c.name)

		return false
	}

	if head.Length > tokenBodyLimit {
		c.refuseTokenBody(head.Method, errBodyTooLarge)

		return false
	}

	if head.Length != 0 && strings.EqualFold(value(head, "Expect"), "100-continue") {
		_, _ = c.out.WriteString("HTTP/1.1 100 Continue" + crlf + crlf)
		_ = c.out.Flush()
	}

	err := c.drainTokenBody(head.Length)
	if err != nil {
		c.refuseTokenBody(head.Method, err)

		return false
	}

	_, _ = fmt.Fprintf(c.out, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n"+
		"Cache-Control: no-store\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		len(tokenResponse), tokenResponse)
	_ = c.out.Flush()

	return false
}

func (c *connection) refuseTokenBody(method string, err error) {
	switch {
	case errors.Is(err, errBodyTooLarge):
		c.refuse(method, http.StatusRequestEntityTooLarge, "request-too-large",
			errBodyTooLarge.Error())
	case errors.Is(err, errBodyTimeout):
		c.refuse(method, http.StatusRequestTimeout, "request-timeout",
			"the request body didn't arrive in time")
	default:
		c.refuse(method, http.StatusBadRequest, "invalid-request", "the body can't be read")
	}
}

func (c *connection) drainTokenBody(length int64) error {
	if length == 0 {
		return nil
	}

	slow := time.AfterFunc(headTimeout, func() { _ = c.sink.CloseWithError(errBodyTimeout) })
	defer slow.Stop()

	if length != httphead.Chunked {
		_, err := io.CopyN(io.Discard, c.source, length)

		return errors.Join(err)
	}

	read, err := io.Copy(io.Discard,
		io.LimitReader(httputil.NewChunkedReader(c.source), tokenBodyLimit+1))
	if err != nil || read > tokenBodyLimit {
		return errors.Join(err, map[bool]error{true: errBodyTooLarge}[read > tokenBodyLimit])
	}

	var end [len(crlf)]byte

	_, err = io.ReadFull(c.source, end[:])
	if err != nil || string(end[:]) != crlf {
		return fmt.Errorf("%w: trailers", httphead.ErrInvalid)
	}

	return nil
}
