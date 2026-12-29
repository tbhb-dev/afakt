// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/cmdutiltest"
)

func TestTree(t *testing.T) {
	t.Parallel()

	var f factory.Factory

	cmd, _ := root.NewCmdRoot(f)
	cmdutiltest.CheckTree(t, cmd)
}

// A hook whose list refuses everything must never pass silently.
func FuzzHook(f *testing.F) {
	f.Fuzz(func(t *testing.T, input string) {
		var (
			deps     factory.Factory
			out, log strings.Builder
			mode     cmdutil.OutputMode
		)

		deps.Stdout = &out
		deps.LogRefusal = func(line string) { log.WriteString(line) }
		deps.Getenv = func(string) string { return "" }
		deps.Refused = func(string, string) (string, error) { return "make\ntest", nil }
		cmd, _ := root.NewCmdRoot(deps)
		cmd.SetArgs([]string{"agent", "check-command"})
		cmd.SetIn(strings.NewReader(input))

		status := cmdutil.Exit(cmd.Execute(), io.Discard, mode)
		denied := status == 0 && strings.Contains(out.String(), `"permissionDecision":"deny"`) &&
			strings.HasPrefix(
				log.String(),
				"af: refused: ",
			) && strings.Count(log.String(), "\n") == 1

		if !denied && (status != 2 || out.Len() != 0) {
			t.Errorf("exit %d, output %q, log %q", status, out.String(), log.String())
		}
	})
}
