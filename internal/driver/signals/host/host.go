// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the signals driver of the system that a program is built for.
package host

import "go.tbhb.dev/afakt/internal/driver/signals"

var _ signals.Driver = Driver{}

// New returns this system's driver.
func New() Driver { return Driver{} }
