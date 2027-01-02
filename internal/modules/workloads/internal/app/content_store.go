// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"time"
)

// ContentStore is the object store that holds the bytes.
type ContentStore interface {
	// Put stores data as a new object, and returns the store's ID of its bytes.
	Put(ctx context.Context, name string, data []byte) (nuid string, err error)
	// Get returns the bytes of the object with this name and ID, at most limit
	// bytes and one chunk more. Missing metadata or a different ID gives
	// [workloads.ErrContentDamaged]. Missing chunks give a shorter result.
	Get(ctx context.Context, name, nuid string, limit int64) ([]byte, error)
	// Remove removes the object's bytes and its metadata, and nothing else. It
	// succeeds if there's nothing to remove. An empty nuid means that the record
	// never learned it. A different ID in the object's metadata gives
	// [workloads.ErrContentDamaged] and leaves the object in place.
	Remove(ctx context.Context, name, nuid string) error
	// RemoveLeftovers removes what broken writes have left behind: each object
	// whose name starts with prefix and that no record knows, and each object's
	// bytes that no name refers to. Only what's older than before goes. It asks
	// recorded again right before it removes something, and what has changed or
	// can't be read stays.
	RemoveLeftovers(ctx context.Context, prefix string, before time.Time, recorded Recorded) error
}

// Recorded says whether a record names this object, by its name or its NUID. The
// name can be empty.
type Recorded func(ctx context.Context, name, nuid string) (bool, error)
