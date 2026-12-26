// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process checks and ends processes on macOS hosts.
package process

// System is the process driver for macOS.
type System struct{}

// Groups reports that this system can end a process with all its children.
func (System) Groups() bool { return true }
