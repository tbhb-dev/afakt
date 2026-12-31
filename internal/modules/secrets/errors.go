// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"errors"
	"fmt"
)

// Errors from secret records.
var (
	ErrInvalidName = errors.New("invalid secret name")
	ErrNotFound    = errors.New("secret not found")
	ErrNameTaken   = errors.New("secret name already exists in the project")
	ErrStale       = errors.New("the secret changed or was deleted")
	ErrTransition  = errors.New("invalid secret state transition")
)

// ErrDatabaseUnavailable means that the database couldn't answer when somebody read a
// secret's record or an LLM profile.
var ErrDatabaseUnavailable = errors.New("database unavailable")

// Failures that a value store's callers tell apart.
var (
	// ErrSecretNotFound means that the key has no item.
	ErrSecretNotFound = errors.New("secret not found")
	// ErrSecretExists means that the key already has an item.
	ErrSecretExists = errors.New("secret exists")
	// ErrSecretStoreLocked means that a person has to open the store first.
	ErrSecretStoreLocked = errors.New("secret store locked")
	// ErrSecretStoreDenied means that the system, a person or the store's own
	// check refused access. A retry fails until a person changes something.
	ErrSecretStoreDenied = errors.New("secret store access denied")
	// ErrSecretStoreUnavailable means that the store can't answer now.
	ErrSecretStoreUnavailable = errors.New("secret store unavailable")
	// ErrNoSecretStore means that this system has no store for secrets.
	ErrNoSecretStore = fmt.Errorf("%w: afakt has none for this system", ErrSecretStoreUnavailable)
	// ErrSecretStoreUnanswered means that the store didn't answer within the
	// time that a call gets. The call may still finish later.
	ErrSecretStoreUnanswered = errors.New("secret store didn't answer in time")
	// ErrSecretTooLarge means that the value is larger than the store allows.
	ErrSecretTooLarge = errors.New("secret too large")
	// ErrSignInTooLarge means that the store can't hold a sign-in of the type, so
	// nobody should sign in for it.
	ErrSignInTooLarge = fmt.Errorf("%w: the store can't hold this sign-in", ErrSecretTooLarge)
	// ErrPostgres means that the server uses PostgreSQL with the system's store of secrets,
	// so it can't create any.
	ErrPostgres = fmt.Errorf("%w: the database is PostgreSQL", ErrSecretStoreUnavailable)
)

// PutPendingError reports a failed wait for a write that may still finish.
type PutPendingError struct{ Err error }

func (e *PutPendingError) Error() string { return e.Err.Error() }
func (e *PutPendingError) Unwrap() error { return e.Err }

// Error is the only error of a call of a provider.
type Error struct {
	Code Code
	// Detail is in afakt's own words. It never holds a value, or text from a
	// vendor or its tool.
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return string(e.Code)
	}

	return string(e.Code) + ": " + e.Detail
}

// ErrInvalidSignIn is the only error of ParseAgySignIn, because the error of a JSON decoder
// can quote the value.
var ErrInvalidSignIn = errors.New("invalid sign-in")

// Refusals of the service. Its other errors come from the ports.
var (
	// ErrAuditUnavailable means that the audit entry couldn't be written, so
	// nothing else happened.
	ErrAuditUnavailable = errors.New("audit-unavailable")
	// ErrUnknownType means that the secret's type isn't one of afakt's.
	ErrUnknownType = errors.New("unknown-type")
	// ErrTypeUnavailable means that no provider is configured for the secret's type.
	ErrTypeUnavailable = errors.New("type-unavailable")
	// ErrNotAllowed means that the type doesn't allow this use.
	ErrNotAllowed = errors.New("not-allowed")
	// ErrUnusable means that the secret's state rules out its value.
	ErrUnusable = errors.New("secret-unusable")
	// ErrNoImageToken means that no checked secret can read afakt's private image.
	ErrNoImageToken = errors.New("image-token-missing")
)
