// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package builds has an errcheck finding in each file, one of which only a
// build without cgo compiles.
package builds

import "os"

// Plain is in every build.
func Plain() {
	os.Remove("plain")
}
