// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !cgo

package builds

import "os"

// WithoutCgo is only in a build without cgo.
func WithoutCgo() {
	os.Remove("nocgo")
}
