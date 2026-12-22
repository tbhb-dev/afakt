// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package show_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/config/show"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
)

func TestNewCmdShow(t *testing.T) {
	t.Parallel()

	var deps factory.Factory

	called := false
	cmd := show.NewCmdShow(deps, func(args []string) error {
		called = len(args) == 1 && args[0] == "port"

		return nil
	})
	cmd.SetArgs([]string{"port"})

	err := cmd.ExecuteContext(t.Context())
	if err != nil || !called {
		t.Fatalf("runner called with expected arguments: %t, error: %v", called, err)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	err := show.Run(nil)
	if err == nil || err.Error() != "afakt config show isn't available yet" {
		t.Fatalf("unexpected error: %v", err)
	}
}
