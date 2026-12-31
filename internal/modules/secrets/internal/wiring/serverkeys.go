// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package wiring

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// ServerKeys is the module's [secrets.ServerKeys]. Only the module of identity gets it.
type ServerKeys struct{ services *Services }

var _ secrets.ServerKeys = (*ServerKeys)(nil)

// NewServerKeys returns the [secrets.ServerKeys] of the module, which calls its services.
func NewServerKeys(services *Services) *ServerKeys { return &ServerKeys{services} }

// WriteServerKey does what [secrets.ServerKeys] says.
func (k *ServerKeys) WriteServerKey(ctx context.Context, name string, key secrets.Bytes) error {
	service, _, err := k.services.Get()
	if err != nil {
		return err
	}

	return service.WriteServerKey(ctx, name, key)
}

// ReadServerKey does what [secrets.ServerKeys] says.
func (k *ServerKeys) ReadServerKey(ctx context.Context, name string) (secrets.Bytes, error) {
	service, _, err := k.services.Get()
	if err != nil {
		return secrets.Bytes{}, err
	}

	return service.ReadServerKey(ctx, name)
}

// DeleteServerKey does what [secrets.ServerKeys] says.
func (k *ServerKeys) DeleteServerKey(ctx context.Context, name string) error {
	service, _, err := k.services.Get()
	if err != nil {
		return err
	}

	return service.DeleteServerKey(ctx, name)
}

// ListServerKeys does what [secrets.ServerKeys] says.
func (k *ServerKeys) ListServerKeys(ctx context.Context) ([]string, error) {
	service, _, err := k.services.Get()
	if err != nil {
		return nil, err
	}

	return service.ListServerKeys(ctx)
}
