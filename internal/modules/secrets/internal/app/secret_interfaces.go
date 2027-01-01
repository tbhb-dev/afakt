// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// Records persists secret records, never values. A change to a record that moved on
// or was deleted since the caller read it fails with secrets.ErrStale.
type Records interface {
	// InsertSecret fails with secrets.ErrNameTaken while another secret of the
	// project that isn't deleted has the name.
	InsertSecret(ctx context.Context, record secrets.Secret) error
	// ListSecrets returns the records that aren't deleted, sorted by the bytes of their names.
	ListSecrets(ctx context.Context) ([]secrets.Secret, error)
	// ReadSecret also returns deleted records.
	ReadSecret(ctx context.Context, id string) (secrets.Secret, error)
	// GetSecretsByIDs returns the records, also deleted ones, for IDs that exist.
	GetSecretsByIDs(ctx context.Context, ids []string) (map[string]secrets.Secret, error)
	// MoveSecretVersion replaces version from with a higher one. A reserved
	// number that was never used leaves a gap. The new value is ready or unchecked.
	MoveSecretVersion(ctx context.Context, id string, from uint64, value secrets.Value) error
	// SetSecretState changes the state of the record as the caller read it.
	// Moving to secrets.Deleted deletes it and frees its name.
	SetSecretState(
		ctx context.Context,
		read secrets.Secret,
		next secrets.State,
		reason string,
	) error
}

// AuditLog keeps the records of the actions of secrets. A record stays after its
// secret is deleted, and can come before the record of a new secret.
type AuditLog interface {
	// Logger logs the actions of [actions.All]. Log returns once the record of a new
	// secret or of a grant is durable.
	audit.Logger
	// Has reports whether the log has a record of the action for the secret.
	Has(ctx context.Context, action audit.Action, secretID string) (bool, error)
}

// Authority is the server's hold on its database.
type Authority interface {
	// Held asks whether the server still has it.
	Held(ctx context.Context) error
}

// ValueStore keeps the values of secrets, each the encoded data of one version. An item
// never changes: a new value gets a new key. A locked or unavailable store never reports an item as missing.
type ValueStore interface {
	// Put writes a new item. It fails with secrets.ErrSecretExists if the key has one.
	// If the call can still write after returning, it returns a *secrets.PutPendingError,
	// and settled closes once that write can no longer change the store. Otherwise settled
	// is nil.
	Put(ctx context.Context, key string, value []byte) (settled <-chan struct{}, err error)
	// Get returns the value.
	Get(ctx context.Context, key string) ([]byte, error)
	// Delete deletes the item. Deleting a missing item succeeds.
	Delete(ctx context.Context, key string) error
	// List returns the keys that start with prefix, sorted as plain strings, so
	// version 10 comes before 2.
	List(ctx context.Context, prefix string) ([]string, error)
	// Status reports what the store can do, and as its error why it doesn't
	// work right now.
	Status(ctx context.Context) (secrets.StoreCapabilities, error)
}

// Provider completes and checks secrets of one type. It stores nothing. It gets only data
// that fits the schema of its type.
// Call it only through this package, which limits and guards each call.
// A provider starts its goroutines with safego.Go.
type Provider interface {
	// Complete takes the space around what a person supplied, and refuses data that
	// can't be of this type. It also says when the secret ends, if the type tells. For
	// Codex, it returns the file byte for byte, and only Check refuses it.
	Complete(data secrets.Data) (secrets.Result, error)
	// Check validates data and returns metadata about its account or expiry.
	Check(ctx context.Context, home string, data secrets.Data) (secrets.Account, error)
}

// Placeholderer is a provider that can make a token substitute without secret data.
type Placeholderer interface {
	Placeholder() string
}

// Preparer is a Provider that can tell before a sign-in whether its Check can
// work. Call it only through this package, like Provider.
type Preparer interface {
	// Prepare says whether Check can work here, before a person signs in. It
	// returns the absolute path of the program for that sign-in. home is an empty
	// folder for the vendor's tool.
	Prepare(ctx context.Context, home string) (tool string, err error)
}

// Refresher is a Provider whose data changes in use. Call it only through
// this package.
type Refresher interface {
	// Refresh has the vendor's tool replace data that's about to end. home is an empty
	// folder that the caller removes after saving the replacement. It returns
	// an error if the tool didn't replace the data.
	Refresh(ctx context.Context, home string, data secrets.Data) (secrets.Result, error)
}
