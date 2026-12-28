// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/app/secrets"
)

const private = 0o700

// state returns a folder that exists, by a path without links, in a tree that only this
// user can change.
func state(t *testing.T) string {
	t.Helper()

	folder, err := filepath.EvalSymlinks(t.TempDir()) // On a Mac, /tmp is a link.
	requireOK(t, err)

	return folder
}

// open lets every user change what's in folder, and, with sticky, only the owner of an
// entry delete or rename it.
func open(t *testing.T, folder string, sticky bool) {
	t.Helper()

	mode := os.FileMode(0o777) // #nosec G302 -- Another user can write.
	if sticky {
		mode |= os.ModeSticky
	}

	requireOK(t, os.Chmod(folder, mode))
}

// Every segment of the path counts, whether the path reaches it by name or through a link.
func TestTrustedPath(t *testing.T) {
	t.Parallel()

	const (
		below = "tree/above/below"
		sides = "side"
	)

	// An open folder is the one that the case lets every user change. A sticky one, such as
	// /tmp, lets only the owner of an entry rename or delete it.
	//nolint:exhaustruct_v5 // Each case sets the fields it needs.
	for name, test := range map[string]struct {
		open       string
		sticky     bool
		path, want string
		wantErr    error
	}{
		"plain path":       {path: below, want: below},
		"link is followed": {path: "link/below", want: below},
		"sticky folder":    {open: sides, sticky: true, path: sides, want: sides},
		"open first folder": {
			open: "tree", path: below, wantErr: secrets.ErrOpenFolder,
		},
		"open middle folder": {
			open: "tree/above", path: below, wantErr: secrets.ErrOpenFolder,
		},
		"open last folder": {open: below, path: below, wantErr: secrets.ErrOpenFolder},
		"open folder behind a link": {
			open: "tree", path: "link/below", wantErr: secrets.ErrOpenFolder,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root := state(t)
			for _, folder := range []string{below, sides} {
				requireOK(t, os.MkdirAll(filepath.Join(root, folder), private))
			}

			above, link := filepath.Join(root, "tree", "above"), filepath.Join(root, "link")
			requireOK(t, os.Symlink(above, link))

			if test.open != "" {
				open(t, filepath.Join(root, test.open), test.sticky)
			}

			got, err := trustedPath(filepath.Join(root, test.path))
			if test.want != "" {
				test.want = filepath.Join(root, test.want)
			}

			wrong := !errors.Is(err, test.wantErr) || (test.wantErr == nil) != (err == nil)
			if got != test.want || wrong {
				t.Errorf("trustedPath(%s) = %q, %v, want %q, %v",
					test.path, got, err, test.want, test.wantErr)
			}
		})
	}
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestTrustedPathLoop(t *testing.T) {
	t.Parallel()

	loop := filepath.Join(state(t), "loop")

	requireOK(t, os.Symlink(loop, loop))

	_, err := trustedPath(loop)
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("a loop of links: %v", err)
	}
}

func TestReplaceable(t *testing.T) {
	t.Parallel()

	if replaceable(os.Geteuid(), private) || !replaceable(os.Geteuid()+1, private) {
		t.Error("another user's folder has to be unsafe, and only that one")
	}
}

// An owner that the system can't name is refused, whatever the number says. Only the
// Windows driver gives none.
func TestUnsafeUnknownOwner(t *testing.T) {
	t.Parallel()

	if !unsafe(os.Geteuid(), false, private) || !unsafe(0, false, private) {
		t.Error("an unknown owner has to be refused")
	}

	if unsafe(os.Geteuid(), true, private) {
		t.Error("this user's own private folder has to pass")
	}
}
