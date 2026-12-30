// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstore_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/host"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

func TestUnsupported(t *testing.T) {
	t.Parallel()

	driver := host.New()
	if _, unavailable := driver.Driver.(secret.Unavailable); !unavailable {
		t.Skip("this host has a system secret store")
	}

	ctx, store := t.Context(), secretstore.New(driver)
	_, get := store.Get(ctx, "afakt/d/s/1")
	_, list := store.List(ctx, "afakt/")
	_, status := store.Status(ctx)
	_, put := store.Put(ctx, "afakt/d/s/1", []byte("made-up"))

	for name, err := range map[string]error{
		"Put":    put,
		"Get":    get,
		"Delete": store.Delete(ctx, "afakt/d/s/1"),
		"List":   list,
		"Status": status,
	} {
		if !errors.Is(err, secrets.ErrNoSecretStore) ||
			!errors.Is(err, secrets.ErrSecretStoreUnavailable) {
			t.Errorf("%s = %v, want no secret store", name, err)
		}
	}
}
