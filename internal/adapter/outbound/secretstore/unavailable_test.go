// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstore_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore"
	"go.tbhb.dev/afakt/internal/driver/secret"
)

func TestUnavailable(t *testing.T) {
	t.Parallel()

	ctx, driver := t.Context(), secretstore.Unavailable{}
	_, get := driver.Get(ctx, "key")
	_, list := driver.List(ctx)
	_, status := driver.Status(ctx)

	for i, err := range []error{
		driver.Put(ctx, "key", nil), get, driver.Delete(ctx, "key"), list, status,
	} {
		if !errors.Is(err, secret.ErrNoStore) || errors.Is(err, secret.ErrUnavailable) {
			t.Errorf("call %d = %v, want no store", i, err)
		}
	}
}
