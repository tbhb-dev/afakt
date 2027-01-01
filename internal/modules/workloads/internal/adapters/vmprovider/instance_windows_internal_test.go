// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package vmprovider

import (
	"os"
	"syscall"
	"testing"
)

func assertDiskReleased(t *testing.T, path string, wantSparse bool) {
	t.Helper()

	stat, err := os.Stat(path)
	if err != nil || stat == nil {
		t.Fatal(err)

		return
	}

	data, ok := stat.Sys().(*syscall.Win32FileAttributeData)
	// 0x200 is FILE_ATTRIBUTE_SPARSE_FILE.
	if isSparse := ok && data.FileAttributes&0x200 != 0; isSparse != wantSparse {
		t.Fatalf("%s: sparse=%t, want %t", path, isSparse, wantSparse)
	}
}
