// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

// Package filestest makes the links that tests need, the way of the system that a
// test runs on.
package filestest

import (
	"os"
	"testing"
)

// Link makes link lead to the folder target, as afaktup does: with a symbolic link
// here.
func Link(tb testing.TB, link, target string) {
	tb.Helper()

	err := os.Symlink(target, link)
	if err != nil {
		tb.Fatal(err)
	}
}
