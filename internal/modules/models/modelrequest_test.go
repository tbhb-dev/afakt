// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/models"
)

func TestModelAddressError(t *testing.T) {
	t.Parallel()

	err := &models.ModelAddressError{Name: "provider.test", Kind: "private address"}
	if err.Error() != "refused the address of provider.test: private address" {
		t.Errorf("got %q", err)
	}
}
