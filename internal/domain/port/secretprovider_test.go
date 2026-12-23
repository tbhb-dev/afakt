// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/port"
)

func TestSecretValueAndErrorText(t *testing.T) {
	t.Parallel()

	data := []byte("made-up")
	value := port.NewSecretValue(data)
	data[0] = 'x'
	copy(value.Reveal(), "xx")
	zero := new(port.SecretValue).Reveal()
	if got := string(value.Reveal()); got != "made-up" || zero != nil {
		t.Errorf("Reveal() = %q and, of a zero value, %q", got, zero)
	}

	bare := &port.SecretError{Code: port.SecretTimeout, Detail: "", Granted: false}
	full := &port.SecretError{Code: port.SecretTimeout, Detail: "late", Granted: false}
	if bare.Error() != "timeout" || full.Error() != "timeout: late" {
		t.Errorf("Error() = %q and %q", bare, full)
	}
}
