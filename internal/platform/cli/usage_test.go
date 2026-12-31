// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// A usage error is in the format that the arguments ask for, although Cobra stopped
// before it had read all of them.
func TestUsageMode(t *testing.T) {
	t.Parallel()

	const asJSON = "--" + cli.ModeJSON

	root := new(cobra.Command)
	output := cli.RegisterOutputFlags(root, prefix)

	list := new(cobra.Command)
	list.Use = "list"
	list.Flags().String("name", "", "")
	root.AddCommand(list)

	err := list.ParseFlags(nil) // This adds the root's flags to the command's.
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		ran    *cobra.Command
		args   []string
		format string
	}{
		{list, []string{"--wrong", asJSON}, cli.ModeJSON},
		{list, []string{"--name", asJSON}, cli.ModePlain},
		{list, []string{"--", asJSON}, cli.ModePlain},
		{new(cobra.Command), []string{asJSON}, ""},
	} {
		got := output.UsageMode(test.ran, errFlag, test.args, environment(nil).Getenv)
		if got.Format != test.format {
			t.Errorf("%q: format %q, want %q", test.args, got.Format, test.format)
		}
	}
}
