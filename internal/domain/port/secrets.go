// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// ErrDatabaseUnavailable means that the database couldn't answer when somebody read a
// secret's record or an LLM profile.
var ErrDatabaseUnavailable = errors.New("database unavailable")

// SecretStore persists secret records, never values. A change to a record that moved on
// or was deleted since the caller read it fails with secret.ErrStale.
type SecretStore interface {
	// InsertSecret fails with secret.ErrNameTaken while another secret of the
	// project that isn't deleted has the name.
	InsertSecret(ctx context.Context, record secret.Secret) error
	// ListSecrets returns the records that aren't deleted, sorted by the bytes of their names.
	ListSecrets(ctx context.Context) ([]secret.Secret, error)
	// ReadSecret also returns deleted records.
	ReadSecret(ctx context.Context, id string) (secret.Secret, error)
	// MoveSecretVersion replaces version from with a higher one. A reserved
	// number that was never used leaves a gap. The new value is ready or unchecked.
	MoveSecretVersion(ctx context.Context, id string, from uint64, value secret.Value) error
	// SetSecretState changes the state of the record as the caller read it.
	// Moving to secret.Deleted deletes it and frees its name.
	SetSecretState(ctx context.Context, read secret.Secret, next secret.State, reason string) error
}
