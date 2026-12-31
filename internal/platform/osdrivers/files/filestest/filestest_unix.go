// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

// Package filestest changes who can use a file, the way of the system that a test
// runs on.
package filestest

import (
	"os"
	"testing"
)

const othersRead = 0o044 // The group and everybody else.

// LetOthersRead gives every user of the computer the right to read path.
func LetOthersRead(tb testing.TB, path string) {
	tb.Helper()

	info, err := os.Stat(path)
	if err == nil {
		err = os.Chmod(path, info.Mode().Perm()|othersRead)
	}

	if err != nil {
		tb.Fatal(err)
	}
}
