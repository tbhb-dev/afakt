// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package skills_test checks the skills that the repository gives to agents.
package skills_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Codex and Antigravity read the first folder, and Claude Code reads the second.
// The copies are regular files, because Windows often breaks symlinks.
const shared, claude = ".agents/skills", ".claude/skills"

// Every command takes it.
const helpFlag = "--help"

var (
	codePattern    = regexp.MustCompile("(?ms)^[ \t]*```[^\n]*\n(.*?)^[ \t]*```|`([^`\n]+)`")
	commandPattern = regexp.MustCompile(`(?m)^  ([a-z][a-z-]*) `)
	flagPattern    = regexp.MustCompile(`(?m)^ +(?:-[a-z], )?(--[a-z][a-z-]*)`)
)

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

func help(t *testing.T, program string, args ...string) string {
	t.Helper()

	args = append(args, helpFlag)

	// #nosec G204 G702 -- Bazel names the program, and its own help names the arguments.
	out, err := exec.CommandContext(t.Context(), program, args...).Output()
	if err != nil {
		t.Fatalf("%s %s: %v", program, strings.Join(args, " "), err)
	}

	return string(out)
}

func flags(text string) map[string]bool {
	found := map[string]bool{}
	for _, match := range flagPattern.FindAllStringSubmatch(text, -1) {
		found[match[1]] = true
	}

	return found
}

// read asks a program for its af kb commands.
func read(t *testing.T, program string) commands {
	t.Helper()

	group := help(t, program, "kb")
	found := commands{"": flags(group)}
	_, list, _ := strings.Cut(group, "Available Commands:\n")
	list, _, _ = strings.Cut(list, "\n\n")

	for _, match := range commandPattern.FindAllStringSubmatch(list, -1) {
		found[match[1]] = flags(help(t, program, "kb", match[1]))
	}

	if len(found) == 1 {
		t.Fatalf("%s: no commands in the help of kb:\n%s", program, group)
	}

	return found
}

// both keeps what each of the two programs has.
func both(one, other commands) commands {
	found := commands{}

	for name, own := range one {
		if theirs, ok := other[name]; ok {
			found[name] = maps.Clone(own)
			maps.DeleteFunc(found[name], func(flag string, _ bool) bool { return !theirs[flag] })
		}
	}

	return found
}

// fragments returns each code span and each line of a code block, and the text
// that's left without them.
func fragments(text string) ([]string, string) {
	matches := codePattern.FindAllStringSubmatch(text, -1)
	found := make([]string, 0, len(matches))

	for _, match := range matches {
		found = append(found, strings.Split(match[1]+match[2], "\n")...)
	}

	return found, codePattern.ReplaceAllString(text, "")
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

// mistakes lists what a skill names that known doesn't have.
func mistakes(text string, known commands) []string {
	var found, alone []string

	code, prose := fragments(text)
	calls := false

	for _, fragment := range code {
		command, words, runs := call(fragment)
		switch {
		case runs:
			calls = true

			found = append(found, wrong(command, words, known)...)
		case strings.HasPrefix(fragment, "--"):
			alone = append(alone, strings.Fields(fragment)[0])
		}
	}

	// A flag alone belongs to some af kb command, in a skill that runs one.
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

	known := both(read(t, os.Getenv("AF_BINARY")), read(t, os.Getenv("AF_NEXT_BINARY")))

	for name, text := range files(t, shared) {
		for _, mistake := range mistakes(text, known) {
			t.Errorf("%s/%s: %s", shared, name, mistake)
		}
	}
}

func TestMistakes(t *testing.T) {
	t.Parallel()

	known := commands{
		"":      {helpFlag: true},
		"check": {"--all": true, helpFlag: true},
		"query": {"--root": true, helpFlag: true},
	}

	for _, test := range []struct{ text, want string }{
		{"`af kb` and `af kb check --all`, then `--root`.", ""},
		{"`bazelisk run //cmd/af-next -- kb query --root=. type:Term | grep --count x`", ""},
		{"`bazel test //docs:kb_check_test --config=ci` and `--config`.", ""},
		{"`af kb find`", "unknown command: af kb find"},
		{"```sh\nbazelisk run //cmd/af -- kb find\n```", "unknown command: af kb find"},
		{"`af kb query --all`", "unknown flag of af kb query: --all"},
		{"`af --socket=x kb check`", "unknown flag of af kb check: --socket"},
		{"`af kb check -x`", "unknown flag of af kb check: -x"},
		{"`af kb check` takes `--every`.", "unknown flag: --every"},
		{"Run af kb check.", "write each af kb command as code, so that this test reads it"},
	} {
		if got := strings.Join(mistakes(test.text, known), "; "); got != test.want {
			t.Errorf("%q: got %q, want %q", test.text, got, test.want)
		}
	}
}
