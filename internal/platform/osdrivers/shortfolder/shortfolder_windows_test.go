// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shortfolder_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder"
)

// A temporary folder that's short enough stays.
func TestParent(t *testing.T) {
	t.Parallel()

	if got := shortfolder.Parent(`C:\tmp`, "af"); got != `C:\tmp` {
		t.Errorf(`got %s, want C:\tmp`, got)
	}
}
