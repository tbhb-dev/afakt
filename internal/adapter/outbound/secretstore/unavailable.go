// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstore

import (
	"context"

	"go.tbhb.dev/afakt/internal/driver/secret"
)

// Unavailable is the driver of a build that has no store. Every call fails with
// [secret.ErrNoStore].
type Unavailable struct{}

var _ secret.Driver = Unavailable{}

// Put fails.
func (Unavailable) Put(context.Context, string, []byte) error { return secret.ErrNoStore }

// Get fails.
func (Unavailable) Get(context.Context, string) ([]byte, error) { return nil, secret.ErrNoStore }

// Delete fails.
func (Unavailable) Delete(context.Context, string) error { return secret.ErrNoStore }

// List fails.
func (Unavailable) List(context.Context) ([]string, error) { return nil, secret.ErrNoStore }

// Status fails, without capabilities.
func (Unavailable) Status(context.Context) (secret.Capabilities, error) {
	var none secret.Capabilities

	return none, secret.ErrNoStore
}
