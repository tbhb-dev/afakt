// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package builds has an errcheck finding in each file except both.go. Only a
// build without cgo compiles the files named nocgo.
package builds

import "os"

// Plain is in every build.
func Plain() {
	os.Remove("plain")
}
