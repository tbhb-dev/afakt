// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks this system's service manager.
package host

import "go.tbhb.dev/afakt/internal/driver/macos/service"

// NamedWorkerRefusal succeeds because named workers can start on macOS.
func NamedWorkerRefusal() error { return nil }

// New returns this system's driver.
func New() service.Driver { return service.New() }
