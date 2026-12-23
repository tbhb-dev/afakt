// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/port"
)

func TestSecretValueReveal(t *testing.T) {
	t.Parallel()

	var zero port.SecretValue
	if got := zero.Reveal(); got != nil {
		t.Errorf("zero Reveal() = %q, want nil", got)
	}

	data := []byte("made-up")
	value := port.NewSecretValue(data)
	data[0] = 'x'
	copy(value.Reveal(), "xx")

	if got := string(value.Reveal()); got != "made-up" {
		t.Errorf("Reveal() = %q after its copies changed, want %q", got, "made-up")
	}
}

func TestSecretErrorText(t *testing.T) {
	t.Parallel()

	for detail, want := range map[string]string{
		"":          "value-refused",
		"not found": "value-refused: not found",
	} {
		err := &port.SecretError{Code: port.SecretValueRefused, Detail: detail, Granted: false}
		if got := err.Error(); got != want {
			t.Errorf("Error() = %q, want %q", got, want)
		}
	}
}
