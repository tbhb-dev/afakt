// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package statetest_test runs af's state over the real Credential Manager of the
// user that runs it. A logon over a network has none, and fails here.
package statetest_test

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate/afstatetest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files/filestest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/host"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// ownName puts a name of this run in front of each item's name.
type ownName struct {
	host.Store

	run string
}

func (o ownName) Put(ctx context.Context, name string, value []byte) error {
	return o.Store.Put(ctx, o.run+name, value)
}

func (o ownName) Get(ctx context.Context, name string) ([]byte, error) {
	return o.Store.Get(ctx, o.run+name)
}

func (o ownName) Delete(ctx context.Context, name string) error {
	return o.Store.Delete(ctx, o.run+name)
}

func newStore() ownName {
	return ownName{Store: host.New(), run: "test_" + rand.Text() + "/"}
}

func TestCredentialManager(t *testing.T) {
	t.Parallel()

	afstatetest.Run(t, afstate.New(filepath.Join(t.TempDir(), "af"), newStore()))
}

// A folder that others can read is closed before anything is written into it, and
// so is the key's file.
func TestPrivateFolder(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "af")

	err := os.Mkdir(folder, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	filestest.LetOthersRead(t, folder)

	authority := spiffetest.NewAuthority(t, "prod.example.com")
	err = afstate.New(folder, newStore()).SignIn(t.Context(), true,
		func(_ context.Context, key spiffe.Key, _ bool) (identity.LocalSignIn, error) {
			return afstatetest.SignIn(t, authority, key, 1), nil
		})

	err = errors.Join(err, files.CheckPrivate(folder),
		files.CheckPrivateFile(filepath.Join(folder, "af.key")))
	if err != nil {
		t.Error(err)
	}
}
