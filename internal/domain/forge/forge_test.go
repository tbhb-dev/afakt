// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/forge"
)

func TestError(t *testing.T) {
	t.Parallel()

	if (&forge.Error{Kind: forge.Moved}).Error() != string(forge.Moved) {
		t.Error("wrong text")
	}
}
