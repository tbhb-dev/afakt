// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/port"
)

func TestSecretKey(t *testing.T) {
	t.Parallel()

	got := port.SecretKey("deployment", "secret", 10)
	if want := "afakt/deployment/secret/10"; got != want {
		t.Errorf("SecretKey() = %q, want %q", got, want)
	}
}
