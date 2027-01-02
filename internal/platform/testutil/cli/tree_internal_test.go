// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"fmt"
	"slices"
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

const (
	errNotRunnable  = ": namespace must not be runnable"
	errNamespace    = ": expected one or two nouns"
	errMustRunnable = ": leaf command must be runnable"
	errAction       = ": expected one or two nouns and a verb"
)

type shapeCase struct {
	hasSubcommands bool
	runnable       bool
	want           []string
}

func namespaceShapeCases(full string, allowRunnable bool) []shapeCase {
	var runnableParent []string
	if !allowRunnable {
		runnableParent = []string{full + errNotRunnable}
	}

	return []shapeCase{
		{true, true, runnableParent},
		{true, false, nil},
		{false, true, []string{full + errAction}},
		{false, false, []string{full + errMustRunnable, full + errAction}},
	}
}

func leafShapeCases(full string) []shapeCase {
	return []shapeCase{
		{true, true, []string{full + errNotRunnable, full + errNamespace}},
		{true, false, []string{full + errNamespace}},
		{false, true, nil},
		{false, false, []string{full + errMustRunnable}},
	}
}

func TestCheckShape(t *testing.T) {
	t.Parallel()

	classes := []struct {
		name  string
		full  string
		cases []shapeCase
	}{
		{"agent namespace", "af agent", namespaceShapeCases("af agent", true)},
		{"workload namespace", "af workload", namespaceShapeCases("af workload", true)},
		{
			"worker token namespace",
			"afakt worker token",
			namespaceShapeCases("afakt worker token", true),
		},
		{"ordinary namespace", "afakt config", namespaceShapeCases("afakt config", false)},
		{"unexpected runnable namespace", "afakt llm", namespaceShapeCases("afakt llm", false)},
		{
			"leaf and action-shaped parent",
			"af workload list",
			leafShapeCases("af workload list"),
		},
	}

	for _, class := range classes {
		for _, item := range class.cases {
			var got []string

			checkShape(
				class.full,
				item.hasSubcommands,
				item.runnable,
				func(format string, args ...any) {
					got = append(got, fmt.Sprintf(format, args...))
				},
			)

			if !slices.Equal(got, item.want) {
				t.Errorf("%s (%q, hasSubcommands=%t, runnable=%t): got %q, want %q",
					class.name, class.full, item.hasSubcommands, item.runnable, got, item.want)
			}
		}
	}
}
