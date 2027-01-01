// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build (!darwin || !cgo) && !windows

package host

import (
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
)

// New returns a store that reports every call as unavailable, because this
// build has no driver for a system store.
func New() Store {
	return Store{Driver: secret.Unavailable{}}
}

// ForbidPrompts does nothing, because this build has no store that opens a window.
func (Store) ForbidPrompts() error { return nil }
