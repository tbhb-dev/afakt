// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/port"
)

func TestSecretValue(t *testing.T) {
	t.Parallel()

	data := []byte("made-up")
	value := port.NewSecretValue(data)
	data[0] = 'x'

	copy(value.Reveal(), "xx")

	if got := string(value.Reveal()); got != "made-up" || new(port.SecretValue).Reveal() != nil {
		t.Errorf("Reveal() = %q, or a zero value reveals bytes", got)
	}
}
