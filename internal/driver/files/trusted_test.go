// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/driver/files"
)

// trustedRoot returns a new folder below none that another user can change.
func trustedRoot(t *testing.T) string {
	t.Helper()

	if os.Geteuid() < 0 {
		t.Skip("this system has no user IDs")
	}

	//nolint:usetesting // Each folder above it has to be safe, also outside Bazel.
	made, err := os.MkdirTemp("/tmp", "afakt")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(made) })

	root, err := filepath.EvalSymlinks(made)
	if err != nil {
		t.Fatal(err)
	}

	return root
}

// A path is trusted only if each folder and link on the way to it is safe.
func TestTrustedPathRefusesOthers(t *testing.T) {
	t.Parallel()

	root, me := trustedRoot(t), os.Geteuid()

	rapid.Check(t, func(run *rapid.T) {
		top, err := os.MkdirTemp(root, "run")
		if err != nil {
			run.Fatal(err)
		}

		path, users, safe := top, map[string]int{}, true

		for _, name := range []string{"a", "b", "c"} {
			path = filepath.Join(path, name)
			mode := rapid.SampledFrom([]fs.FileMode{
				0o700, 0o755, 0o775, 0o757, 0o777 | fs.ModeSticky,
			}).Draw(run, "mode")
			users[name] = rapid.SampledFrom([]int{me, 0, me + 1, -1}).Draw(run, "user")

			err = errors.Join(os.Mkdir(path, 0o700), os.Chmod(path, mode))
			if err != nil {
				run.Fatal(err)
			}

			others := mode&fs.ModeSticky == 0 && mode&0o022 != 0
			safe = safe && !others && (users[name] == me || users[name] == 0)
		}

		// A user of -1 stands for one that the system doesn't say.
		got, err := files.TrustedPath(path, func(info os.FileInfo) (int, bool) {
			user, made := users[info.Name()]
			if !made {
				return me, true
			}

			return user, user >= 0
		})

		if safe && (err != nil || got != path) || !safe && !errors.Is(err, files.ErrUnsafe) {
			run.Fatalf("safe %t: got %q, %v", safe, got, err)
		}
	})
}

func TestTrustedPathFollowsLinks(t *testing.T) {
	t.Parallel()

	root := trustedRoot(t)
	real, open := filepath.Join(root, "real"), filepath.Join(root, "open")
	owner := func(os.FileInfo) (int, bool) { return os.Geteuid(), true }

	err := errors.Join(
		os.Mkdir(real, 0o700),
		os.Mkdir(open, 0o700),
		os.Chmod(open, 0o777), // #nosec G302 -- Others can write here.
		os.Symlink("real", filepath.Join(root, "relative")),
		os.Symlink(real, filepath.Join(root, "absolute")),
		os.Symlink(open, filepath.Join(root, "unsafe")),
		os.Symlink("loop", filepath.Join(root, "loop")),
	)
	if err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]error{
		"relative": nil, "absolute": nil, "unsafe": files.ErrUnsafe,
		"loop": os.ErrInvalid, "missing": fs.ErrNotExist,
	} {
		got, err := files.TrustedPath(filepath.Join(root, name), owner)
		if !errors.Is(err, want) || (want == nil) != (got == real) {
			t.Errorf("%s: got %q, %v, want %v", name, got, err, want)
		}
	}
}
