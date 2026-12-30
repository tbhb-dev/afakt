// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models

import "errors"

var (
	// ErrModelCertificate reports that the model provider's certificate isn't accepted.
	ErrModelCertificate = errors.New("model provider's certificate isn't accepted")
	// ErrModelServerUnreachable reports that no connection to the server could be
	// made, so the server got nothing of the request.
	ErrModelServerUnreachable = errors.New("the server can't be reached")
	// ErrModelServerHung reports that the established server connection timed out.
	ErrModelServerHung = errors.New("the server stopped answering")
)

// ModelAddressError reports that afakt doesn't connect to an address that the name
// of the model provider has. Its text is afakt's own, so it can go to a log.
type ModelAddressError struct {
	// Name is what was looked up. Kind is a fixed text, such as "private address".
	Name, Kind string
}

func (e *ModelAddressError) Error() string {
	return "refused the address of " + e.Name + ": " + e.Kind
}

// Errors from LLM profile validation and storage.
var (
	ErrNotFound            = errors.New("LLM profile not found")
	ErrExists              = errors.New("LLM profile already exists in the project")
	ErrNotReady            = errors.New("LLM profile is not ready")
	ErrStale               = errors.New("the LLM profile changed or was deleted")
	ErrUnknownProvider     = errors.New("unknown LLM provider")
	ErrInvalidName         = errors.New("invalid LLM profile name")
	ErrInvalidRef          = errors.New("invalid LLM profile reference")
	ErrInvalidID           = errors.New("invalid LLM profile ID")
	ErrSecretTypeMismatch  = errors.New("secret type does not match LLM provider")
	ErrSecretDeleted       = errors.New("profile secret has been deleted")
	ErrSecretNeedsRotation = errors.New("profile secret needs rotation")
	ErrSecretMissing       = errors.New("profile secret value is missing")
)
