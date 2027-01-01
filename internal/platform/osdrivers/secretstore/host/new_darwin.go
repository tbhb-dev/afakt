// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package host

import (
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/macos"
)

// New returns a store in the user's login keychain.
func New() Store {
	// Without a home folder the path doesn't exist, so calls report unavailable.
	home, _ := os.UserHomeDir()

	return NewKeychain(filepath.Join(home, "Library", "Keychains", "login.keychain-db"))
}

// NewKeychain returns a store in the keychain file at path.
func NewKeychain(path string) Store {
	return Store{Driver: macos.NewKeychain(path)}
}

// ForbidPrompts makes a call that would open a window fail instead. macOS has this
// setting for a whole process, so it holds for every keychain store of the program.
func (Store) ForbidPrompts() error { return macos.ForbidPrompts() }
