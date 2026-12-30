// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import "context"

// NewSecret is a request to check and store a new secret.
type NewSecret struct {
	Record    Secret // Project, name and type.
	Data      Data
	SkipCheck bool
	Actor     string
}

// Manager is what the server's API does with secrets. No method returns a value.
type Manager interface {
	// List returns the records of the secrets that aren't deleted, sorted by name.
	List(ctx context.Context) ([]Secret, error)
	// View returns the record of one secret that isn't deleted.
	View(ctx context.Context, secretID string) (Secret, error)
	// Prepare says whether Create could store a secret like record, and stores nothing. It
	// returns the absolute path of the program for the person's sign-in, or "" if skipCheck
	// is set or the type needs no program.
	Prepare(ctx context.Context, record Secret, skipCheck bool) (tool string, err error)
	// Create checks a new secret, and stores its record and data. It fails with
	// [ErrUnknownType] for a type that no module has registered.
	Create(ctx context.Context, request NewSecret) (Secret, error)
}
