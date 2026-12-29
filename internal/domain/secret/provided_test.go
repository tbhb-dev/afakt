// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

func TestBytes(t *testing.T) {
	t.Parallel()

	data := []byte("made-up")
	value := secret.NewBytes(data)
	data[0] = 'x'

	copy(value.Reveal(), "xx")

	if got := string(value.Reveal()); got != "made-up" || new(secret.Bytes).Reveal() != nil {
		t.Errorf("Reveal() = %q, or a zero value reveals bytes", got)
	}
}
