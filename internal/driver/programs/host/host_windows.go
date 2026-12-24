// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the driver for installed programs of the system that a
// program is built for.
package host

import "go.tbhb.dev/afakt/internal/driver/windows/programs"

// Driver finds and links the programs of one user.
type Driver = programs.Driver
