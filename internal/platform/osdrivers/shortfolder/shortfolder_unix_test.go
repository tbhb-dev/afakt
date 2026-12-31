// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package shortfolder_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder"
)

// Linux and macOS have /tmp, whatever their temporary folder is.
func TestParent(t *testing.T) {
	t.Parallel()

	if got := shortfolder.Parent("/var/long/temporary", "af"); got != "/tmp" {
		t.Errorf("got %s, want /tmp", got)
	}
}
