// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"errors"
	"fmt"
	"strconv"
)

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
)

// SecretValueStoreCapabilities describes what a store does with its items.
type SecretValueStoreCapabilities struct {
	// GuardsPrograms says that other programs of the same user are kept out.
	GuardsPrograms bool
	// MayPrompt says that a call can open a window and wait for a person.
	MayPrompt bool
	// MaxBytes is the size of the largest value, or zero without a known limit.
	MaxBytes int
}

// SecretPutPendingError reports a failed wait for a write that may still finish.
// Done closes once that attempt can no longer change the store.
type SecretPutPendingError struct {
	Done <-chan struct{}
	Err  error
}

func (e *SecretPutPendingError) Error() string { return e.Err.Error() }
func (e *SecretPutPendingError) Unwrap() error { return e.Err }

// SecretKey is the key of one version of a secret. The deployment ID keeps two
// servers on one machine apart.
func SecretKey(deploymentID, secretID string, version uint64) string {
	return "afakt/" + deploymentID + "/" + secretID + "/" + strconv.FormatUint(version, 10)
}
