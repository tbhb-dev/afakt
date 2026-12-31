// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// Each of these is refused before anything reaches a supervisor.
func TestEarlyRefusals(t *testing.T) {
	t.Parallel()

	handle, plan, provider := new(guest), new(boot), new(Provider)

	// Nothing can be made under a device.
	handle.logPath, plan.Socket = "/dev/null/log", "/dev/null/afakt/a/control"
	provider.Sockets = strings.Repeat("x", maxSocketPath)

	_, logErr := handle.openSupervisorLog()
	_, listenErr := plan.listen(nil)
	deep := provider.CheckControlPath()

	if logErr == nil || listenErr == nil || !errors.Is(deep, os.ErrInvalid) {
		t.Fatal(logErr, listenErr, deep)
	}
}
