// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the folders driver of the system that a program is built for.
package host

import (
	"go.tbhb.dev/afakt/internal/driver/folders"
	system "go.tbhb.dev/afakt/internal/driver/windows/folders"
)

// New returns this system's driver.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New() folders.Resolver { return system.Resolver{} }
