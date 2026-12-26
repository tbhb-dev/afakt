// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package secret has the interface to a host's store of secret values. The
// package host picks what else secret providers need of a system.
package secret

import (
	"context"
	"errors"
)

// Failures that a Driver's callers tell apart.
var (
	// ErrNotFound means that the key has no item.
	ErrNotFound = errors.New("secret not found")
	// ErrExists means that the key already has an item.
	ErrExists = errors.New("secret exists")
	// ErrLocked means that a person has to open the store first.
	ErrLocked = errors.New("secret store locked")
	// ErrDenied means that the system or a person refused access.
	ErrDenied = errors.New("secret store access denied")
	// ErrUnavailable means that the store can't answer now.
	ErrUnavailable = errors.New("secret store unavailable")
	// ErrNoStore means that this system has no store for secrets.
	ErrNoStore = errors.New("no secret store on this system")
	// ErrTooLarge means that the value is larger than the store allows.
	ErrTooLarge = errors.New("secret too large")
)

// Capabilities describes what a store does with its items.
type Capabilities struct {
	// GuardsPrograms says that other programs of the same user are kept out.
	GuardsPrograms bool
	// MayPrompt says that a call can open a window and wait for a person.
	MayPrompt bool
	// MaxBytes is the size of the largest value, or zero without a known limit.
	MaxBytes int
}

// Driver keeps items in one store of a host.
type Driver interface {
	// Put writes a new item. It fails with ErrExists if the key has one.
	Put(ctx context.Context, key string, value []byte) error
	// Get returns the item.
	Get(ctx context.Context, key string) ([]byte, error)
	// Delete deletes the item.
	Delete(ctx context.Context, key string) error
	// List returns the keys of the items, in any order.
	List(ctx context.Context) ([]string, error)
	// Status reports what the store can do, and as its error why it doesn't
	// work right now.
	Status(ctx context.Context) (Capabilities, error)
}
