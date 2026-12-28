// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin || !cgo

package secretstore_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

func TestUnsupported(t *testing.T) {
	t.Parallel()

	ctx, store := t.Context(), secretstore.New()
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
		if !errors.Is(err, secret.ErrNoSecretStore) ||
			!errors.Is(err, secret.ErrSecretStoreUnavailable) {
			t.Errorf("%s = %v, want no secret store", name, err)
		}
	}
}
