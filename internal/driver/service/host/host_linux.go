// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks this system's service manager.
package host

import (
	linux "go.tbhb.dev/afakt/internal/driver/linux/service"
	"go.tbhb.dev/afakt/internal/driver/service"
)

// NamedWorkerRefusal returns the startup error for a named worker.
func NamedWorkerRefusal() error { return linux.ErrNamedWorker }

// New returns this system's driver.
func New() service.Unsupported { return service.Unsupported{} }
