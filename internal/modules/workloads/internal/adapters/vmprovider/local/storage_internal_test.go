// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
)

// boot has a provider whose folders are in folders of the test.
type boot struct{ provider vmprovider.Provider }

// newBoot returns a boot whose folders are in folders of the test. The folder for the
// assets is open to others.
func newBoot(t *testing.T) *boot {
	t.Helper()

	err := Unavailable()
	if err != nil {
		t.Skip(err)
	}

	var made boot

	made.provider.Assets, made.provider.Cache = t.TempDir(), t.TempDir()
	made.provider.State = filepath.Join(made.provider.Assets, "local")
	made.provider.Sockets = "/" + strings.Repeat("a", 69) // The longest that fits.

	//nolint:gosec // The folders start open to others.
	err = errors.Join(os.Chmod(made.provider.Assets, 0o755), os.Chmod(made.provider.Cache, 0o755))
	if err != nil {
		t.Fatal(err)
	}

	return &made
}

// A folder for logs is only there if the operator has no assets folder of their own.
func TestStorage(t *testing.T) {
	t.Parallel()

	for _, logs := range []string{"", t.TempDir()} {
		made := newBoot(t)
		made.provider.Logs = logs

		err := storage(made.provider)
		if err != nil {
			t.Fatal(err)
		}

		_, err = os.Stat(filepath.Join(made.provider.Assets, "workspace.ext4"))
		if err != nil {
			t.Error(err)
		}

		for _, folder := range []string{
			made.provider.Assets, made.provider.State, made.provider.Cache, logs,
		} {
			if folder == "" {
				continue
			}

			info, err := os.Stat(folder)
			if err != nil || info.Mode().Perm() != 0o700 {
				t.Errorf("%s: %v, %v", folder, info, err)
			}
		}
	}
}

// A socket folder that's too deep is refused before anything gets made.
func TestStorageRefuses(t *testing.T) {
	t.Parallel()

	deep := newBoot(t)
	deep.provider.Sockets += "a"

	err := storage(deep.provider)
	_, made := os.Stat(deep.provider.State)

	if !errors.Is(err, os.ErrInvalid) || !errors.Is(made, os.ErrNotExist) {
		t.Errorf("a deep folder: %v, %v", err, made)
	}
}

// A folder that can't be closed to others, or a workspace disk that's damaged, stops
// the start. TestStorage is the same start without either.
func TestStorageFails(t *testing.T) {
	t.Parallel()

	open, damaged := newBoot(t), newBoot(t)
	open.provider.Cache = filepath.Join(open.provider.Cache, "file")
	disk := filepath.Join(damaged.provider.Assets, "workspace.ext4")

	err := errors.Join(
		os.WriteFile(open.provider.Cache, nil, 0o600),
		os.WriteFile(disk, []byte("data"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	for want, made := range map[string]*boot{
		open.provider.Cache: open, disk + ": it holds data": damaged,
	} {
		err := storage(made.provider)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("without %q: %v", want, err)
		}
	}

	// No disk is made in assets that stayed open.
	_, err = os.Stat(filepath.Join(open.provider.Assets, "workspace.ext4"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a disk beside an open folder: %v", err)
	}
}
