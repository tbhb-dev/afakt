// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
)

// PostgreSQL is the first reason for creating no secrets, and the folder for vendors'
// tools the second. The folder's error can name a path, so it never gets out.
func TestRefusal(t *testing.T) {
	t.Parallel()

	failed := fmt.Errorf("the path /state: %w", os.ErrInvalid)

	for name, test := range map[string]struct {
		postgres, withKey bool
		prepared, want    error
	}{
		"ready":                   {false, false, nil, nil},
		"folder":                  {false, false, failed, secrets.ErrSecretStoreUnavailable},
		"PostgreSQL":              {true, false, nil, secrets.ErrPostgres},
		"PostgreSQL, folder":      {true, false, failed, secrets.ErrPostgres},
		"PostgreSQL, key":         {true, true, nil, nil},
		"PostgreSQL, key, folder": {true, true, failed, secrets.ErrSecretStoreUnavailable},
	} {
		got := app.Refusal(test.postgres, test.withKey, test.prepared)
		if !errors.Is(got, test.want) || got != nil && strings.Contains(got.Error(), "/state") ||
			(!test.postgres || test.withKey) && errors.Is(got, secrets.ErrPostgres) {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}
}
