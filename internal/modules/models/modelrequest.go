// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models

// ModelPlaceholder is what a harness in a workload has in place of a sign-in's token.
const ModelPlaceholder = "placeholder"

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

// ModelResponse is the head of the provider's answer.
type ModelResponse struct {
	Status int
	Header map[string][]string
}
