// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llm_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/llm"
)

func TestModelAddressError(t *testing.T) {
	t.Parallel()

	err := &llm.ModelAddressError{Name: "provider.test", Kind: "private address"}
	if err.Error() != "refused the address of provider.test: private address" {
		t.Errorf("got %q", err)
	}
}
