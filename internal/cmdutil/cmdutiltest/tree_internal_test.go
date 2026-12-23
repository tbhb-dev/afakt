// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cmdutiltest

import (
	"fmt"
	"testing"

	"github.com/spf13/cobra"
)

func TestCheckPathRejectsUnknownAlias(t *testing.T) {
	t.Parallel()

	root := new(cobra.Command)
	root.Use = "afakt"
	worker := new(cobra.Command)
	worker.Use = "worker"
	root.AddCommand(worker)

	start := new(cobra.Command)
	start.Use = "start"
	start.Aliases = []string{"launch"}
	start.Run = func(*cobra.Command, []string) {}

	worker.AddCommand(start)

	var got string

	checkPath(start, func(format string, args ...any) {
		got = fmt.Sprintf(format, args...)
	})

	const want = "afakt worker launch: expected one or two nouns and a verb"
	if got != want {
		t.Errorf("checkPath reported %q, want %q", got, want)
	}
}
