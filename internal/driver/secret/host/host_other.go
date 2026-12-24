// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin || !cgo

// Package host picks the store of secrets of the system that it runs on.
package host

import "go.tbhb.dev/afakt/internal/driver/secret"

// New returns a driver that reports every call as unavailable, because this
// build has none for a system store.
func New() secret.Driver { //nolint:ireturn // The type differs between systems.
	return secret.Unavailable{}
}
