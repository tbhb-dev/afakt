// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package system has an errcheck finding in each file but its test. Only Windows
// builds Named.
package system

import "os"

// Shared is in every build.
func Shared() {
	os.Remove("shared")
}
