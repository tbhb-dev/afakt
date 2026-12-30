// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/testutil/cli"
)

func TestCheckPages(t *testing.T) {
	t.Parallel()

	root := new(cobra.Command)
	root.Use = "afakt"
	root.Short = "Run afakt"
	root.PersistentFlags().BoolP("verbose", "v", false, "verbose output")

	sub := new(cobra.Command)
	sub.Use = "status"
	sub.Short = "Show status"
	sub.Run = func(*cobra.Command, []string) {}

	hidden := new(cobra.Command)
	hidden.Use = "hidden"
	hidden.Short = "Hidden"
	hidden.Hidden = true

	root.AddCommand(sub, hidden)

	dir := t.TempDir()
	rootPage := "\n## Commands\n\n" +
		"[`afakt status`](afakt-status.1.md)\n\n" +
		"## Options\n\n" +
		"`-v`, `--verbose`\n" +
		"`-h`, `--help`\n"
	subPage := "\n## Commands\n\n## Options\n\n`--verbose`\n`-v`\n"
	draftPage := "status: draft\n"

	writeDoc(t, filepath.Join(dir, "afakt.1.md"), rootPage)
	writeDoc(t, filepath.Join(dir, "afakt-status.1.md"), subPage)
	writeDoc(t, filepath.Join(dir, "afakt-future.1.md"), draftPage)

	cli.CheckPages(t, root, dir)
}

func writeDoc(t *testing.T, path, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}
