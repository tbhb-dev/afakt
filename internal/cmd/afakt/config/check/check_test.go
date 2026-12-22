// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/config/check"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
)

func TestNewCmdCheck(t *testing.T) {
	t.Parallel()

	var deps factory.Factory

	called := false
	cmd := check.NewCmdCheck(deps, func() error {
		called = true

		return nil
	})
	cmd.SetArgs([]string{})

	err := cmd.ExecuteContext(t.Context())
	if err != nil || !called {
		t.Fatalf("runner called with expected arguments: %t, error: %v", called, err)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	err := check.Run()
	if err == nil || err.Error() != "afakt config check isn't available yet" {
		t.Fatalf("unexpected error: %v", err)
	}
}
