// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
)

const pagesDir = "../../../../docs/src/content/docs/manual/reference/commands/afakt"

var (
	draft  = regexp.MustCompile(`(?m)^status: draft$`)
	entry  = regexp.MustCompile("(?m)^\\[?`.*$")
	usage  = regexp.MustCompile(`(?m)^ +(?:(-\w), )?(--[a-z][a-z-]*)`)
	option = regexp.MustCompile("`(--?[a-z][a-z-]*)")
)

// TestPages checks that the docs site's page for each visible command has the
// command's subcommands and flags, and nothing else. It skips a draft page for a
// command that doesn't exist.
func TestPages(t *testing.T) {
	t.Parallel()

	var deps factory.Factory

	var want []string

	pages := os.DirFS(pagesDir)

	for _, cmd := range visible(root.NewCmdRoot(deps)) {
		name := page(cmd)
		want = append(want, name)

		text, err := fs.ReadFile(pages, name)
		if err != nil {
			t.Errorf("%s has no page: %v", cmd.CommandPath(), err)

			continue
		}

		listed := entry.FindAllString(section(string(text), "Commands"), -1)
		compare(t, name+" commands", listed, children(cmd))
		compare(t, name+" options", options(section(string(text), "Options")), flags(cmd))
	}

	names, err := fs.Glob(pages, "*.1.md")
	if err != nil {
		t.Fatal(err)
	}

	// A draft page can describe a command that nobody has built yet.
	names = slices.DeleteFunc(names, func(name string) bool {
		text, err := fs.ReadFile(pages, name)

		return err == nil && draft.Match(text) && !slices.Contains(want, name)
	})

	compare(t, "pages", names, want)
}

func compare(t *testing.T, what string, got, want []string) {
	t.Helper()

	slices.Sort(got)
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Errorf("%s: the docs have %q, and the commands have %q", what, got, want)
	}
}

func visible(cmd *cobra.Command) []*cobra.Command {
	found := []*cobra.Command{cmd}

	for _, child := range cmd.Commands() {
		if !child.Hidden {
			found = append(found, visible(child)...)
		}
	}

	return found
}

func page(cmd *cobra.Command) string {
	return strings.ReplaceAll(cmd.CommandPath(), " ", "-") + ".1.md"
}

func children(cmd *cobra.Command) []string {
	var found []string

	for _, child := range cmd.Commands() {
		if !child.Hidden {
			found = append(found, "[`"+child.CommandPath()+"`]("+page(child)+")")
		}
	}

	return found
}

// flags leaves --help to the page for afakt, which covers it for every command.
func flags(cmd *cobra.Command) []string {
	var found []string

	cmd.InitDefaultHelpFlag()

	text := cmd.LocalFlags().FlagUsages() + cmd.InheritedFlags().FlagUsages()
	for _, match := range usage.FindAllStringSubmatch(text, -1) {
		if match[2] == "--help" && cmd.HasParent() {
			continue
		}

		found = append(found, match[2])
		if match[1] != "" {
			found = append(found, match[1])
		}
	}

	return found
}

func options(text string) []string {
	var found []string

	for _, line := range entry.FindAllString(text, -1) {
		for _, match := range option.FindAllStringSubmatch(line, -1) {
			found = append(found, match[1])
		}
	}

	return found
}

// section returns the text below a level 2 heading.
func section(text, heading string) string {
	_, text, _ = strings.Cut(text, "\n## "+heading+"\n")
	text, _, _ = strings.Cut(text, "\n## ")

	return text
}
