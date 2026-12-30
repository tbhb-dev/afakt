// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package host

import (
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/macos"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

// New returns a store in the user's login keychain.
func New() secret.Driver { //nolint:ireturn // The type differs between systems.
	// Without a home folder the path doesn't exist, so calls report unavailable.
	home, _ := os.UserHomeDir()

	return NewKeychain(filepath.Join(home, "Library", "Keychains", "login.keychain-db"))
}

// NewKeychain returns a store in the keychain file at path.
func NewKeychain(path string) secret.Driver { //nolint:ireturn // As New does.
	return macos.NewKeychain(path)
}
