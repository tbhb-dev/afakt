// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package keyplace_test

import (
	"context"
	"crypto"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/afaktworker"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey/osdrivers/keyplace"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

func TestInFile(t *testing.T) {
	t.Parallel()

	if keyplace.InFile() {
		t.Error("a worker on Windows keeps its key in the Credential Manager")
	}
}

// The key stays in the real Credential Manager over a restart of the worker. Its
// name has the random ID of a new folder, and the test deletes it.
func TestCredentialManager(t *testing.T) {
	t.Parallel()

	folder := workerrecord.Folder{Path: t.TempDir(), Writer: atomicfile.Writer{Fail: nil}}
	keeper := workerkey.New(folder, afaktworker.New())

	first, err := keeper.Key(t.Context())
	if errors.Is(err, secrets.ErrNoSecretStore) {
		t.Skip(err) // This build of the module of secrets has no driver.
	}

	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	t.Cleanup(func() {
		// The test's context has ended here.
		err := keeper.Delete(context.WithoutCancel(t.Context()))
		if err != nil {
			t.Error(err)
		}
	})

	again, err := workerkey.New(folder, afaktworker.New()).Key(t.Context())
	if err != nil {
		t.Fatal(err)

		return
	}

	private, comparable := first.Reveal().(interface {
		Equal(other crypto.PrivateKey) bool
	})
	if !comparable || !private.Equal(again.Reveal()) {
		t.Error("the key changed at a restart")
	}
}
