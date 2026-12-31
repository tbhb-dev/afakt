// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/models"
)

// swapPlaceholder puts the token where the harness's placeholder stands. Any other
// credential stays, and the provider decides about it. With the token goes the
// credential's account ID, if it has one.
func swapPlaceholder(
	header []models.HeaderField, credential func() (Credential, error),
) ([]models.HeaderField, error) {
	const bearer = "Bearer "

	account := ""

	for index, field := range header {
		if !strings.EqualFold(field.Name, "Authorization") ||
			field.Value != bearer+models.ModelPlaceholder {
			continue
		}

		value, err := credential()
		if err != nil {
			return nil, err
		}

		header[index].Value = bearer + value.Token
		account = value.AccountID
	}

	if account == "" {
		return header, nil
	}

	return setAccount(header, account), nil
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

// NewCallerRefusal is the refusal of a request whose caller the server doesn't
// accept, before it reaches the gateway. A 403 is final, so the harness doesn't try
// again.
func NewCallerRefusal(status int, code, message string) *RefusalError {
	return &RefusalError{status, code, message, nil, status == http.StatusForbidden}
}

// Error returns the code and the message.
func (r *RefusalError) Error() string { return r.Code + ": " + r.message }

// Unwrap returns the failed read behind the refusal, if there was one.
func (r *RefusalError) Unwrap() error { return r.cause }

// Write answers in the shape of Anthropic's errors, so that the harness shows
// the message. Codex shows the same error.message.
func (r *RefusalError) Write(writer http.ResponseWriter) {
	kind := "invalid_request_error"

	switch r.Status {
	case http.StatusUnauthorized:
		kind = "authentication_error"
	case http.StatusForbidden:
		kind = "permission_error"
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
