// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The setting that keeps the key in the worker's folder, on every system.

package workerkey_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files/filestest"
)

// With the setting, a join and a restart use no store: the key is a file.
func TestSettingUsesNoStore(t *testing.T) {
	t.Parallel()

	home, kept := folder(t), newStore()
	kept.fake.Fail(secrets.ErrNoSecretStore)

	made := key(t, workerkey.New(home, kept).InWorkerFolder())
	join(t, home)

	if !made.Equal(key(t, workerkey.New(home, kept).InWorkerFolder())) {
		t.Error("another key after a restart")
	}

	if len(kept.wrote) != 0 || !slices.Contains(files(t, home), "lasting.key") {
		t.Errorf("%d writes to the store, folder %v", len(kept.wrote), files(t, home))
	}
}

// Without the setting, a system whose keys are in its store fails with the name of
// the setting, and writes no file.
func TestMissingStoreWithoutSetting(t *testing.T) {
	t.Parallel()

	home, kept := folder(t), newStore()
	kept.fake.Fail(secrets.ErrNoSecretStore)

	got, err := workerkey.New(home, kept).KeepInFile(false).Key(t.Context())
	if got.Reveal() != nil || !errors.Is(err, secrets.ErrNoSecretStore) ||
		!strings.Contains(err.Error(), "--key-in-file") ||
		!strings.Contains(err.Error(), "AFAKT_NEXT_WORKER_KEY_IN_FILE=true") {
		t.Fatalf("got a key: %t, %v", got.Reveal() != nil, err)
	}

	if slices.Contains(files(t, home), "lasting.key") {
		t.Error("the keeper wrote a file that nobody asked for")
	}
}

// A file of the setting that others can read is refused, also where the system says
// that with an access list and not with a mode.
func TestSettingRefusesAFileOfOthers(t *testing.T) {
	t.Parallel()

	home, kept := folder(t), newStore()
	key(t, workerkey.New(home, kept).InWorkerFolder())

	path := filepath.Join(home.Path, "lasting.key")
	filestest.LetOthersRead(t, path)

	got, err := workerkey.New(home, kept).InWorkerFolder().Key(t.Context())
	if got.Reveal() != nil || !errors.Is(err, fs.ErrPermission) ||
		!strings.Contains(err.Error(), path) {
		t.Fatalf("got a key: %t, %v", got.Reveal() != nil, err)
	}
}
