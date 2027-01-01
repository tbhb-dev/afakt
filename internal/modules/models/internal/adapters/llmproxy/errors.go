// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/httphead"
)

// retryAfter tells an agent when to send a request again that got no answer from the server. With 1 second, or
// without the field, Codex gives up within 30 seconds, and the server can be away longer than that for an update.
const retryAfter = "Retry-After: 5" + crlf

// refuseHead answers a head that can't be read. An agent that left in the middle
// of one gets no answer.
func (c *connection) refuseHead(err error) {
	switch {
	case errors.Is(err, errHeadTimeout):
		c.refuse("", http.StatusRequestTimeout, "head-timeout",
			"the request's head didn't arrive in time")
	case errors.Is(err, httphead.ErrTooLarge):
		c.refuse("", http.StatusRequestHeaderFieldsTooLarge, "head-too-large",
			"the request's head is over 64 KiB")
	case errors.Is(err, httphead.ErrInvalid):
		c.refuse("", http.StatusBadRequest, "invalid-request", "the request can't be read")
	}
}

// refuseSend answers a request that the link couldn't carry. Any other failure
// closes the connection, which the agent takes for a network error, and tries
// again by itself.
func (c *connection) refuseSend(method string, err error, badBody bool) {
	switch {
	case errors.Is(err, models.ErrModelServerUnreachable):
		c.refuse(method, http.StatusServiceUnavailable, "server-unavailable",
			"the afakt server can't be reached or doesn't answer. The request can be sent again")
	case errors.Is(err, models.ErrModelServerHung):
		c.refuse(method, http.StatusGatewayTimeout, "server-hung",
			"the afakt server stopped answering. The request can be sent again")
	case badBody:
		c.refuse(method, http.StatusBadRequest, "invalid-request", "the body can't be read")
	}
}

// refuse writes the proxy's own answer in the shape of Anthropic's errors, so
// that the harness shows the message. The connection closes after it.
func (c *connection) refuse(method string, status int, code, message string) {
	kind := "invalid_request_error"
	if status >= http.StatusInternalServerError {
		kind = "api_error"
	}

	// Every message is a constant, and Go's quoting of those is valid JSON.
	body := `{"type":"error","error":{"type":` + strconv.Quote(kind) + `,"message":` +
		strconv.Quote("afakt LLM gateway: "+code+": "+message) + "}}\n"

	// The proxy's only 503 and 504 are for the server that gave no answer.
	retry := ""
	if status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout {
		retry = retryAfter
	}

	_, _ = fmt.Fprintf(c.out, "HTTP/1.1 %d %s\r\nAfakt-Llm-Gateway-Error: %s\r\n%s"+
		"Content-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n",
		status, http.StatusText(status), code, retry, len(body))

	if method != http.MethodHead {
		_, _ = c.out.WriteString(body)
	}

	// A failed write means the agent is gone, and nobody is left to tell.
	_ = c.out.Flush()
}
