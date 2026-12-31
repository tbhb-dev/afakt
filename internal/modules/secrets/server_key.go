// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import "context"

// ServerKeys is what the module of identity gets from secrets: a place for the server's
// own keys, in the same store as the values of secrets and apart from them. No person
// created such a key, so it has no record. Each method needs the server's lock on its
// database.
type ServerKeys interface {
	// WriteServerKey keeps a new key. It fails with [ErrSecretExists] if the name has one,
	// and replaces nothing.
	WriteServerKey(ctx context.Context, name string, key Bytes) error
	// ReadServerKey fails with [ErrSecretNotFound] if the name has no key.
	ReadServerKey(ctx context.Context, name string) (Bytes, error)
	// DeleteServerKey deletes the key. A name without one is no error.
	DeleteServerKey(ctx context.Context, name string) error
	// ListServerKeys returns the names that have a key, so that the server finds one that
	// an interrupted change left.
	ListServerKeys(ctx context.Context) ([]string, error)
}
