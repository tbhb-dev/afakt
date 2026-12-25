// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"errors"
	"io"
)

// ErrModelServerUnreachable reports that no connection to the server could be
// made, so the server got nothing of the request.
var ErrModelServerUnreachable = errors.New("the server can't be reached")

// ErrModelServerHung reports that the established server connection timed out.
var ErrModelServerHung = errors.New("the server stopped answering")

// ModelLink carries a model request from a supervisor to the server.
type ModelLink interface {
	// Send streams message, the harness's request as message/http, and returns
	// the head of the server's answer. Host is the name that the harness
	// connected to. Ending the context ends the request, the answer included.
	// Send or a read of the answer can return an error matching
	// ErrModelServerHung if the connection stops responding. The server
	// might already have received the request.
	Send(ctx context.Context, host string, message io.Reader) (ModelResponse, error)
}
