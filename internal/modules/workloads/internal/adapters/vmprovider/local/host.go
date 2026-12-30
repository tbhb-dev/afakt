// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package local reaches the folders of the workloads from the server on this
// computer for the named worker that keeps them.
package local

import (
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
)

// Unavailable returns the driver's reason why this system can't run workloads.
func Unavailable() error { return errors.Join(osdrivers.CheckWorkloads()) }
