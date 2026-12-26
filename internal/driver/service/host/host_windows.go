// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks this system's service manager.
package host

import "go.tbhb.dev/afakt/internal/driver/service"

// NamedWorkerRefusal leaves the local workload driver to report unavailability.
func NamedWorkerRefusal() error { return nil }

// New returns this system's driver.
func New() service.Unsupported { return service.Unsupported{} }
