// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files_test

import (
	"os"
	"testing"
)

func makeLink(t *testing.T, link, target string) error {
	t.Helper()

	return os.Symlink(target, link)
}
