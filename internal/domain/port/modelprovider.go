// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"errors"
	"io"
)

// ModelPlaceholder is what a harness in a workload has in place of a sign-in's token.
const ModelPlaceholder = "placeholder"

// ErrModelCertificate reports that the model provider's certificate isn't accepted.
var ErrModelCertificate = errors.New("model provider's certificate isn't accepted")

// ModelAddressError reports that afakt doesn't connect to an address that the name
// of the model provider has. Its text is afakt's own, so it can go to a log.
type ModelAddressError struct {
	// Name is what was looked up. Kind is a fixed text, such as "private address".
	Name, Kind string
}

func (e *ModelAddressError) Error() string {
	return "refused the address of " + e.Name + ": " + e.Kind
}

// HeaderField is one header line of a request.
type HeaderField struct{ Name, Value string }

// ModelRequest is a model request as it goes to the provider, with the real
// credential if it needs one.
type ModelRequest struct {
	// Target is the path and query.
	Method, Target string
	// Header holds the header lines in the order they're sent. One is Host, and
	// the host of the request's [ModelScope] replaces its value.
	Header []HeaderField
	Body   []byte
}

// ModelScope identifies the only requests that may share an upstream connection. A
// request without a secret has only the workload's ID and the host.
type ModelScope struct {
	WorkloadID, SecretID string
	SecretVersion        uint64
	// Host is the provider's, which the request goes to. It never comes from the guest.
	Host string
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
	// Send returns the head of the provider's answer. The caller controls how long
	// to wait for it through ctx. Send never sends a request twice, and returns a
	// redirect without following it. The text of an error can
	// quote the provider's bytes. Those of ErrModelCertificate and
	// [*ModelAddressError] in its chain don't.
	Send(ctx context.Context, scope ModelScope, request ModelRequest) (ModelResponse, error)
}
