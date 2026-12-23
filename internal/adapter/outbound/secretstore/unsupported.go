// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin || !cgo

package secretstore

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// New returns a store that reports every call as unavailable, because this
// build has no adapter for a system store.
func New() port.SecretValueStore { //nolint:ireturn // The type differs between systems.
	return unsupported{}
}

type unsupported struct{}

func (unsupported) Put(context.Context, string, []byte) error {
	return port.ErrSecretStoreUnavailable
}

func (unsupported) Get(context.Context, string) ([]byte, error) {
	return nil, port.ErrSecretStoreUnavailable
}

func (unsupported) Delete(context.Context, string) error { return port.ErrSecretStoreUnavailable }

func (unsupported) List(context.Context, string) ([]string, error) {
	return nil, port.ErrSecretStoreUnavailable
}

func (unsupported) Status(context.Context) (port.SecretValueStoreCapabilities, error) {
	var none port.SecretValueStoreCapabilities

	return none, port.ErrSecretStoreUnavailable
}
