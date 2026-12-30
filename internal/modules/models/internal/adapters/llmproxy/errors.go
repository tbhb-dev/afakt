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
			"the afakt server can't be reached. If it isn't running, start it with "+
				"`afakt server start`. If it's running, restart it")
	case errors.Is(err, models.ErrModelServerHung):
		const message = "the afakt server isn't answering model requests. " +
			"Check whether it is paused or needs a restart"

		c.refuse(method, http.StatusGatewayTimeout, "server-hung", message)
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

	_, _ = fmt.Fprintf(c.out, "HTTP/1.1 %d %s\r\nAfakt-Llm-Gateway-Error: %s\r\n"+
		"Content-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n",
		status, http.StatusText(status), code, len(body))

	if method != http.MethodHead {
		_, _ = c.out.WriteString(body)
	}

	// A failed write means the agent is gone, and nobody is left to tell.
	_ = c.out.Flush()
}
