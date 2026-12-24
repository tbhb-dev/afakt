// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"errors"
	"io"
)

// ErrModelRedirect reports that the model provider tried to send the request
// somewhere else, with a redirect or a change of protocol.
var ErrModelRedirect = errors.New("model provider redirected the request")

// HeaderField is one header line of a request.
type HeaderField struct{ Name, Value string }

// ModelRequest is a model request that carries its real credential.
type ModelRequest struct {
	// Target is the path and query.
	Method, Target string
	// Header holds the header lines in the order they're sent.
	Header []HeaderField
	Body   []byte
}

// ModelScope identifies the only requests that may share an upstream connection.
type ModelScope struct {
	WorkloadID, SecretID string
	SecretVersion        uint64
}

// ModelResponse is the provider's answer. Body returns [io.EOF] only when the
// provider ended the answer, and the caller closes it. When the request's
// context ends, the connection closes, which fails a blocked read of Body.
type ModelResponse struct {
	Status int
	Header map[string][]string
	Body   io.ReadCloser
}

// ModelProvider sends model requests to their provider.
type ModelProvider interface {
	// Send returns the head of the provider's answer. It never sends a request
	// twice. The text of an error can quote the provider's bytes.
	Send(ctx context.Context, scope ModelScope, request ModelRequest) (ModelResponse, error)
}
