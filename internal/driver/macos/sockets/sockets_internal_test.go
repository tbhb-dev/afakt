// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

package sockets

import (
	"os"
	"testing"
)

func TestOwned(t *testing.T) {
	t.Parallel()

	mine, err := os.Lstat(t.TempDir())
	if err != nil || !owned(mine) {
		t.Errorf("a folder of this user: %v", err)
	}

	root, err := os.Lstat("/")
	if err != nil || owned(root) != (os.Geteuid() == 0) {
		t.Errorf("the root folder: %v", err)
	}
}
