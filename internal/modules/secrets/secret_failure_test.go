// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

func TestErrorText(t *testing.T) {
	t.Parallel()

	bare := &secrets.Error{Code: secrets.Timeout, Detail: ""}
	full := &secrets.Error{Code: secrets.Timeout, Detail: "late"}

	if bare.Error() != "timeout" || full.Error() != "timeout: late" {
		t.Errorf("Error() = %q and %q", bare, full)
	}
}
