// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/host"
)

// Every system accepts the choice, and macOS then opens no window. The call reaches
// no stored item.
func TestForbidPrompts(t *testing.T) {
	t.Parallel()

	checkForbidden(t, host.New().ForbidPrompts)
}
