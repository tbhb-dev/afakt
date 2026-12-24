// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import "context"

// Unavailable is the Driver of a build that has no store. Every call fails with
// ErrUnavailable.
type Unavailable struct{}

var _ Driver = Unavailable{}

// Put fails.
func (Unavailable) Put(context.Context, string, []byte) error { return ErrUnavailable }

// Get fails.
func (Unavailable) Get(context.Context, string) ([]byte, error) { return nil, ErrUnavailable }

// Delete fails.
func (Unavailable) Delete(context.Context, string) error { return ErrUnavailable }

// List fails.
func (Unavailable) List(context.Context) ([]string, error) { return nil, ErrUnavailable }

// Status fails, without capabilities.
func (Unavailable) Status(context.Context) (Capabilities, error) {
	var none Capabilities

	return none, ErrUnavailable
}
