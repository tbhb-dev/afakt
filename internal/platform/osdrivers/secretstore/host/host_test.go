// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/host"
)

// Every system accepts the choice, and the call reaches no stored item.
func TestForbidPrompts(t *testing.T) {
	t.Parallel()

	err := host.New().ForbidPrompts()
	if err != nil {
		t.Fatal(err)
	}
}
