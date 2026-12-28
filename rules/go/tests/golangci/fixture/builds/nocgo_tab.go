// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build	!cgo

package builds

import "os"

// WithoutCgoTab is only in a build without cgo. Go also takes a tab in the
// constraint, which gofmt would make a space.
func WithoutCgoTab() {
	os.Remove("tab")
	os.Chdir("tab")
}
