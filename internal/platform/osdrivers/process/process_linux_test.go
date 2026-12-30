// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

func TestGroups(t *testing.T) {
	t.Parallel()

	if !process.Groups() {
		t.Error("Linux can end a process group")
	}
}
