// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/files"
)

// makeLink makes a junction. This tree's programs driver makes none.
func makeLink(t *testing.T, link, target string) error {
	t.Helper()

	//nolint:gosec // The test makes both folders in its own folder.
	return exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", link, target).Run()
}

// Windows names a file on a share with a prefix of its own, which goes again.
func TestResolveShare(t *testing.T) {
	t.Parallel()

	local, err := files.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// The share that each drive has for administrators, as CI's runner is one.
	drive := filepath.VolumeName(local)
	letter, rest := strings.TrimSuffix(drive, ":"), strings.TrimPrefix(local, drive)
	share := `\\localhost\` + letter + "$" + rest

	got, err := files.Resolve(share)
	if err != nil || !strings.EqualFold(got, share) {
		t.Errorf("%q became %q: %v", share, got, err)
	}
}
