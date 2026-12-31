// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworker_test

import (
	"crypto/rand"
	"errors"
	"runtime"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/afaktworker"
)

// TestSystemStore runs on the system's own store. On Windows, it uses a name of its
// own and deletes what it wrote.
func TestSystemStore(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "darwin" {
		// New's store is the login keychain here, which no test may touch.
		t.Skip("storetest tests the Keychain with a throwaway one")
	}

	ctx, module, name := t.Context(), afaktworker.New(), "afakt-worker/test-"+rand.Text()

	err := module.Write(ctx, name, []byte("made-up"))
	if errors.Is(err, secrets.ErrNoSecretStore) {
		_, read := module.Read(ctx, name)
		if !errors.Is(read, secrets.ErrNoSecretStore) ||
			!errors.Is(module.Delete(ctx, name), secrets.ErrNoSecretStore) {
			t.Fatalf("a system without a store: read %v", read)
		}

		t.Skip(err)
	}

	t.Cleanup(func() {
		err := module.Delete(t.Context(), name)
		if err != nil {
			t.Log(err)
		}
	})

	value, readErr := module.Read(ctx, name)
	again := module.Write(ctx, name, []byte("another"))
	deleted := module.Delete(ctx, name)
	_, missing := module.Read(ctx, name)

	if errors.Join(err, readErr, deleted) != nil || string(value) != "made-up" ||
		!errors.Is(again, secrets.ErrSecretExists) ||
		!errors.Is(missing, secrets.ErrSecretNotFound) {
		t.Fatalf("write %v, read %q %v, again %v, delete %v, then %v",
			err, value, readErr, again, deleted, missing)
	}
}
