// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

func TestErrorText(t *testing.T) {
	t.Parallel()

	bare := &secret.Error{Code: secret.Timeout, Detail: ""}
	full := &secret.Error{Code: secret.Timeout, Detail: "late"}

	if bare.Error() != "timeout" || full.Error() != "timeout: late" {
		t.Errorf("Error() = %q and %q", bare, full)
	}
}
