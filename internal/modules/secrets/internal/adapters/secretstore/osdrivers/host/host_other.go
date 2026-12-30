// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin || !cgo

// Package host selects the native store of secret values.
package host

import (
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

// New returns a store that reports every call as unavailable, because this
// build has no driver for a system store.
func New() secret.Driver { //nolint:ireturn // The type differs between systems.
	return secret.Unavailable{}
}
