// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	bearer = "Bearer "
	// oauthBeta is the capability that the provider wants with a sign-in's token.
	oauthBeta = "oauth-2025-04-20"
)

// swapCredential puts token where the harness's placeholder stands. The request
// has to carry one bearer credential and nothing else that could be one.
func swapCredential(header []port.HeaderField, token string) ([]port.HeaderField, error) {
	var betas []string

	credentials, position := 0, 0

	for index, field := range header {
		switch strings.ToLower(field.Name) {
		case "authorization":
			credentials, position = credentials+1, index
		case "x-api-key", "proxy-authorization":
			return nil, ambiguousCredential()
		case "anthropic-beta":
			for beta := range strings.SplitSeq(field.Value, ",") {
				betas = append(betas, strings.TrimSpace(beta))
			}
		}
	}

	if credentials != 1 {
		return nil, ambiguousCredential()
	}

	if value, found := strings.CutPrefix(header[position].Value, bearer); !found || value == "" {
		return nil, ambiguousCredential()
	}

	if !slices.Contains(betas, oauthBeta) {
		return nil, refusal(http.StatusBadRequest, "oauth-capability-missing",
			"anthropic-beta doesn't have "+oauthBeta, nil)
	}

	header[position].Value = bearer + token

	return header, nil
}

func ambiguousCredential() error {
	return refusal(http.StatusBadRequest, "ambiguous-credential",
		"the request needs one Authorization field with a bearer token, and no other credential",
		nil)
}

type errorBody struct {
	Type  string      `json:"type"`
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// RefusalError is the gateway's own answer to a request that it doesn't send on. It
// holds no part of the request or of a credential.
type RefusalError struct {
	Status int
	Code   string

	message string
	cause   error
	final   bool // The harness shouldn't try again.
}

func refusal(status int, code, message string, cause error) *RefusalError {
	return &RefusalError{status, code, message, cause, false}
}

// finalRefusal is a refusal that the harness shouldn't answer with another try.
func finalRefusal(status int, code, message string) *RefusalError {
	return &RefusalError{status, code, message, nil, true}
}

// Error returns the code and the message.
func (r *RefusalError) Error() string { return r.Code + ": " + r.message }

// Unwrap returns the failed read behind the refusal, if there was one.
func (r *RefusalError) Unwrap() error { return r.cause }

// Write answers in the shape of Anthropic's errors, so that the harness shows
// the message.
func (r *RefusalError) Write(writer http.ResponseWriter) {
	kind := "invalid_request_error"

	switch r.Status {
	case http.StatusForbidden:
		kind = "permission_error"
	case http.StatusNotFound:
		kind = "not_found_error"
	case http.StatusRequestEntityTooLarge:
		kind = "request_too_large"
	}

	if r.Status >= http.StatusInternalServerError {
		kind = "api_error"
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set(gatewayError, r.Code)

	switch {
	case r.final:
		writer.Header().Set("X-Should-Retry", "false")
	case r.Code == gatewayBusy:
		writer.Header().Set("Retry-After", "1")
	case r.Status == http.StatusServiceUnavailable:
		// With 1 second, or without the field, Codex gives up within 30 seconds.
		writer.Header().Set("Retry-After", "5")
	}

	writer.WriteHeader(r.Status)

	// A failed write means the harness is gone, and nobody is left to tell.
	err := json.NewEncoder(writer).Encode(errorBody{
		Type:  "error",
		Error: errorDetail{Type: kind, Message: "afakt LLM gateway: " + r.Error()},
	})
	if err != nil {
		return
	}
}
