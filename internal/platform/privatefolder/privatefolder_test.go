// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package privatefolder_test

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/privatefolder"
)

// A change of permissions gets one warning, with the use and without the path. A new
// directory, one that's private already, and one that's refused get none.
func TestPrepare(t *testing.T) {
	t.Parallel()

	const shared os.FileMode = 0o750

	var logged strings.Builder

	log := slog.New(slog.NewTextHandler(&logged, nil))
	root := t.TempDir()
	open, link := filepath.Join(root, "open"), filepath.Join(root, "link")

	err := errors.Join(
		os.Mkdir(open, shared),
		os.Symlink(open, link),
	)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(open)
	if err != nil || info.Mode().Perm() != shared {
		t.Skipf("this file system keeps no permissions for others: %v, %v", info, err)
	}

	err = privatefolder.Prepare(t.Context(), log, link, "socket")
	if err == nil || logged.Len() != 0 {
		t.Errorf("symbolic link: %v, log %q", err, logged.String())
	}

	err = errors.Join(
		privatefolder.Prepare(t.Context(), log, open, "socket"),
		privatefolder.Prepare(t.Context(), log, open, "socket"),
		privatefolder.Prepare(t.Context(), log, filepath.Join(root, "new"), "socket"),
	)
	if err != nil {
		t.Fatal(err)
	}

	const want = `level=WARN msg="changed a folder's permissions" folder=socket ` +
		"before=drwxr-x--- after=drwx------\n"

	got := logged.String()
	if !strings.HasSuffix(got, want) || strings.Count(got, "\n") != 1 ||
		strings.Contains(got, root) {
		t.Errorf("log: %q", got)
	}
}
