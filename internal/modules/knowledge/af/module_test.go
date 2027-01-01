// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	knowledge "go.tbhb.dev/afakt/internal/modules/knowledge/af"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Codex and Antigravity read the first folder, and Claude Code reads the second.
// The copies are regular files, because Windows often breaks symlinks.
const shared, claude = ".agents/skills", ".claude/skills"

// Every command takes it.
const helpFlag = "--help"

var codePattern = regexp.MustCompile("(?ms)^[ \t]*```[^\n]*\n(.*?)^[ \t]*```|`([^`\n]+)`|" +
	`(\n(?:[ \t]*\n|[ \t]*(?:[-+*]|[0-9]+[.)])[ \t]+))`)

// commands has the flags of each af kb command. The empty name is af kb itself.
type commands map[string]map[string]bool

func files(t *testing.T, folder string) map[string]string {
	t.Helper()

	found := map[string]string{}
	tree := os.DirFS(folder)

	err := fs.WalkDir(tree, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		data, err := fs.ReadFile(tree, name)
		found[name] = string(data)

		return errors.Join(err)
	})
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func TestCopies(t *testing.T) {
	t.Parallel()

	first, second := files(t, shared), files(t, claude)

	for _, name := range []string{"kb-context/SKILL.md", "kb-write/SKILL.md"} {
		if first[name] == "" {
			t.Errorf("%s/%s is missing or empty", shared, name)
		}
	}

	all := maps.Clone(first)
	maps.Copy(all, second)

	for _, name := range slices.Sorted(maps.Keys(all)) {
		one, inFirst := first[name]
		other, inSecond := second[name]

		if !inFirst || !inSecond || one != other {
			t.Errorf("%s/%s and %s/%s differ", shared, name, claude, name)
		}
	}
}

// read lists the commands below af kb, each with the flags that it takes.
func read(t *testing.T, root *cobra.Command) commands {
	t.Helper()

	group, _, err := root.Find([]string{"kb"})
	if err != nil || len(group.Commands()) == 0 {
		t.Fatalf("no commands below af kb: %v", err)
	}

	found := commands{"": flags(group)}
	for _, command := range group.Commands() {
		found[command.Name()] = flags(command)
	}

	return found
}

func flags(command *cobra.Command) map[string]bool {
	command.InitDefaultHelpFlag()

	found := map[string]bool{}
	add := func(flag *pflag.Flag) { found["--"+flag.Name] = !flag.Hidden }

	command.LocalFlags().VisitAll(add)
	command.InheritedFlags().VisitAll(add)

	return found
}

// next builds the af kb commands of //cmd/af-next, without what they call.
func next(t *testing.T) commands {
	t.Helper()

	var deps knowledge.Deps

	module, err := knowledge.New(deps)
	if err != nil {
		t.Fatal(err)
	}

	root := new(cobra.Command)
	cli.RegisterOutputFlags(root, "AFAKT_NEXT")

	// nilaway can't tell that t.Fatal stops. Without a module, read fails.
	if module != nil {
		module.RegisterCLI(root)
	}

	return read(t, root)
}

// fragments groups code spans and code block lines by paragraph or list item.
// It also returns the prose left without the code.
func fragments(text string) ([][]string, string) {
	found := [][]string{{}}

	for _, match := range codePattern.FindAllStringSubmatch(text, -1) {
		if match[3] != "" {
			found = append(found, []string{})

			continue
		}

		i := len(found) - 1
		found[i] = append(found[i], strings.Split(match[1]+match[2], "\n")...)
	}

	return found, codePattern.ReplaceAllString(text, "$3")
}

// call splits a fragment that runs af kb into the command and the other words of af.
func call(fragment string) (string, []string, bool) {
	words := strings.Fields(fragment)
	if end := slices.IndexFunc(words, func(word string) bool {
		return slices.Contains([]string{"|", "||", "&&", ";", ">"}, word)
	}); end >= 0 {
		words = words[:end]
	}

	group := slices.Index(words, "kb")
	if group < 0 {
		return "", nil, false
	}

	start := group
	for i, word := range words[:group] {
		if word == "af" || word == "af-next" || word == "--" {
			start = i + 1
		}
	}

	after := words[group+1:]
	command := ""

	if i := slices.IndexFunc(after, func(word string) bool {
		return !strings.HasPrefix(word, "-")
	}); i >= 0 {
		command = after[i]
	}

	return command, slices.Concat(words[start:group], after), true
}

// wrong lists what one run of af kb names that known doesn't have.
func wrong(command string, words []string, known commands) []string {
	own, exists := known[command]
	if !exists {
		return []string{"unknown command: af kb " + command}
	}

	var found []string

	for _, word := range words {
		flag, _, _ := strings.Cut(word, "=")
		if strings.HasPrefix(flag, "-") && !own[flag] {
			found = append(found, "unknown flag of af kb "+command+": "+flag)
		}
	}

	return found
}

func checkParagraph(code []string, known commands) ([]string, []string, bool) {
	var found, alone, names []string

	for _, fragment := range code {
		command, words, runs := call(fragment)
		switch {
		case runs:
			found = append(found, wrong(command, words, known)...)
			if !slices.Contains(names, command) {
				names = append(names, command)
			}
		case strings.HasPrefix(fragment, "--"):
			alone = append(alone, strings.Fields(fragment)[0])
		}
	}

	if len(names) == 1 && len(alone) > 0 {
		return append(found, wrong(names[0], alone, known)...), nil, true
	}

	return found, alone, len(names) > 0
}

// mistakes lists what a skill names that known doesn't have.
func mistakes(text string, known commands) []string {
	var found, alone []string

	code, prose := fragments(text)
	calls := false

	for _, paragraph := range code {
		problems, flags, runs := checkParagraph(paragraph, known)
		found = append(found, problems...)

		alone = append(alone, flags...)

		calls = calls || runs
	}

	// A flag without one named command can belong to any af kb command.
	every := map[string]bool{}
	for _, own := range known {
		maps.Copy(every, own)
	}

	for _, flag := range alone {
		if calls && !every[flag] {
			found = append(found, "unknown flag: "+flag)
		}
	}

	if strings.Contains(prose, "af kb") {
		found = append(found, "write each af kb command as code, so that this test reads it")
	}

	return found
}

func TestCommands(t *testing.T) {
	t.Parallel()

	known := next(t)

	for name, text := range files(t, shared) {
		for _, mistake := range mistakes(text, known) {
			t.Errorf("%s/%s: %s", shared, name, mistake)
		}
	}
}

func TestMistakes(t *testing.T) {
	t.Parallel()

	known := commands{
		"":         {helpFlag: true},
		"assemble": {helpFlag: true},
		"check":    {helpFlag: true},
		"query":    {"--all": true, "--root": true, helpFlag: true},
	}

	for _, test := range []struct{ text, want string }{
		{"`af kb` and `af kb query --all`, then `--root`.", ""},
		{"`bazelisk run //cmd/af-next -- kb query --root=. type:Term | grep --count x`", ""},
		{"`bazel test //docs:kb_check_test --config=ci` and `--config`.", ""},
		{"`af kb find`", "unknown command: af kb find"},
		{"```sh\nbazelisk run //cmd/af -- kb find\n```", "unknown command: af kb find"},
		{"`af kb assemble --all`", "unknown flag of af kb assemble: --all"},
		{"`af --socket=x kb check`", "unknown flag of af kb check: --socket"},
		{"`af kb check -x`", "unknown flag of af kb check: -x"},
		{"`af kb check` takes `--every`.", "unknown flag of af kb check: --every"},
		{"- `af kb query` takes `--all`.\n- `af kb assemble` takes `--all`.", "unknown flag of af kb assemble: --all"},
		{"Run af kb check.", "write each af kb command as code, so that this test reads it"},
	} {
		if got := strings.Join(mistakes(test.text, known), "; "); got != test.want {
			t.Errorf("%q: got %q, want %q", test.text, got, test.want)
		}
	}
}
