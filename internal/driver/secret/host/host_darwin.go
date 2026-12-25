// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

// Package host picks the store of secrets of the system that it runs on.
package host

import (
	"go.tbhb.dev/afakt/internal/driver/macos/keychain"
	"go.tbhb.dev/afakt/internal/driver/secret"
)

// New returns the driver of the user's keychains.
func New() secret.Driver { //nolint:ireturn // The type differs between systems.
	return keychain.New()
}
