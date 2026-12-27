// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

func TestKey(t *testing.T) {
	t.Parallel()

	got := secret.Key("deployment", "secret", 10)
	if want := "afakt/deployment/secret/10"; got != want {
		t.Errorf("Key() = %q, want %q", got, want)
	}
}
