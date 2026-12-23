// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin

package server

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/port"
)

//nolint:ireturn // The worker takes the provider port.
func configureWorkloads(context.Context, string) (port.VMProvider, error) {
	return nil, nil //nolint:nilnil // This platform runs no guests.
}
