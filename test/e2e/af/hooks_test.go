// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// hookGroup is the part of a settings file that both harnesses share. Each file
// has one group with one hook.
type hookGroup struct {
	Matcher string `json:"matcher"`
	Hooks   [1]struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	} `json:"hooks"`
}

// TestHookSettings runs the command from each harness's settings file, as after
// an edit that broke a link.
func TestHookSettings(t *testing.T) {
	binary := testkit.Binary(t, os.Getenv("AF_TEST_BINARY"))

	// The settings leave it to the PATH to find af.
	t.Setenv("PATH", filepath.Dir(binary)+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, row := range []struct {
		file, key, call, answer, reader string
		writers                         []string
	}{
		{
			file: ".claude/settings.json", key: "hooks", answer: "additionalContext",
			call: `{"hook_event_name":"PostToolUse","tool_name":"Write","duration_ms":12,` +
				`"tool_input":{"file_path":"docs/src/content/docs/page.md"}}`,
			reader: "Read", writers: []string{"Edit", "Write", "Bash"},
		},
		{
			file: ".agents/hooks.json", key: "kb-check", answer: "overwriteResult",
			call: `{"hookEventName":"PostToolUse","result":"written","error":"",` +
				`"toolCall":{"name":"write_file","args":{"Path":"docs/src/content/docs/page.md"}}}`,
			reader: "read_file", writers: []string{"write_file", "edit_file", "run_command"},
		},
	} {
		group := readHook(t, row.file, row.key)

		// Both harnesses compare the whole name of the tool.
		matcher := regexp.MustCompile("^(?:" + group.Matcher + ")$")
		for _, tool := range append(row.writers, row.reader) {
			if matcher.MatchString(tool) != (tool != row.reader) {
				t.Errorf("%s: %q and the tool %s", row.file, group.Matcher, tool)
			}
		}

		hook := group.Hooks[0]
		name, rest, _ := strings.Cut(hook.Command, " ")
		args := append(strings.Fields(rest), hook.Args...)

		out := runIn(t, brokenCheckout(t), row.call, name, args...)
		if !strings.Contains(out, row.answer) || !strings.Contains(out, "link.broken") {
			t.Errorf("%s: answer: %s", row.file, out)
		}
	}
}

// readHook returns the group of hooks that a settings file has under key.
func readHook(t *testing.T, file, key string) hookGroup {
	t.Helper()

	data, err := os.ReadFile(testkit.Runfile(t, file))
	if err != nil {
		t.Fatal(err)
	}

	var (
		settings map[string]json.RawMessage
		events   map[string][1]hookGroup
	)

	err = json.Unmarshal(data, &settings)
	if err != nil {
		t.Fatal(err)
	}

	err = json.Unmarshal(settings[key], &events)
	if err != nil {
		t.Fatal(err)
	}

	return events["PostToolUse"][0]
}

func brokenCheckout(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	runIn(t, root, "", "git", "init", "-q")

	for name, data := range map[string]string{
		"docs/cue/schema.cue": "package docs\n\n#Common: {}\n#Record: {}\ngeneric: {}\n" +
			"pages: {Index: {}, Standard: {}}\nrecords: {}\n",
		"rules/docs/schemas/docs.cue":                "package docs\n",
		"rules/docs/schemas/frontmatter.schema.json": `{"properties": {"type": {"enum": ["Guide"]}}}`,
		"docs/src/content/docs/page.md":              "---\ntitle: Page\n---\n[broken](missing.md)\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))

		err := os.MkdirAll(filepath.Dir(file), 0o700)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(file, []byte(data), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func runIn(t *testing.T, dir, input, name string, args ...string) string {
	t.Helper()

	// #nosec G204 -- The commands come from this repository.
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}

	return string(out)
}
