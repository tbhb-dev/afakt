// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin || !cgo

package secretstore

import (
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/secret"
)

// New returns a store that reports every call as unavailable, because this
// build has no driver for a system store.
func New() port.SecretValueStore { //nolint:ireturn // The type differs between systems.
	return newStore(secret.Unavailable{})
}
