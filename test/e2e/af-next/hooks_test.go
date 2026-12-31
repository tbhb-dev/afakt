// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// Codex replaces the result of an edit if its hook ends with status 2, as a
// crashed af does.
const noStatus2 = " || exit 1"

// hookGroup is the part of a settings file that all harnesses share. Each file
// has one group with one hook.
type hookGroup struct {
	Matcher string `json:"matcher"`
	Hooks   [1]struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
		Timeout int      `json:"timeout"`
		Async   bool     `json:"async"`
	} `json:"hooks"`
}

// TestHookSettings runs the command from each harness's settings file, as after
// an edit that broke a link.
func TestHookSettings(t *testing.T) {
	// The settings leave it to the PATH to find af, and af-next takes that name at the switch.
	t.Setenv("PATH", installAsAF(t)+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, row := range []struct {
		file, key, call, answer, reader, wrapper string
		writers                                  []string
	}{
		{
			file: ".claude/settings.json", key: "hooks", answer: "additionalContext",
			call: `{"hook_event_name":"PostToolUse","tool_name":"Write","duration_ms":12,` +
				`"tool_input":{"file_path":"docs/src/content/docs/page.md"}}`,
			reader: "Read", writers: []string{"Edit", "Write", "Bash"}, wrapper: "",
		},
		{
			file: ".agents/hooks.json", key: "kb-check", answer: "overwriteResult",
			call: `{"hookEventName":"PostToolUse","result":"written","error":"",` +
				`"toolCall":{"name":"write_file","args":{"Path":"docs/src/content/docs/page.md"}}}`,
			reader: "read_file", writers: []string{"write_file", "edit_file", "run_command"}, wrapper: "",
		},
		{
			file: ".codex/hooks.json", key: "hooks", answer: "additionalContext",
			call: `{"hook_event_name":"PostToolUse","tool_name":"apply_patch","cwd":".",` +
				`"tool_input":{"command":"*** Begin Patch"}}`,
			reader: "view_image", writers: []string{"apply_patch", "Bash"}, wrapper: noStatus2,
		},
	} {
		group := readHook(t, row.file, row.key)

		// All harnesses compare the whole name of the tool.
		matcher := regexp.MustCompile("^(?:" + group.Matcher + ")$")
		for _, tool := range append(row.writers, row.reader) {
			if matcher.MatchString(tool) != (tool != row.reader) {
				t.Errorf("%s: %q and the tool %s", row.file, group.Matcher, tool)
			}
		}

		hook := group.Hooks[0]
		line := strings.Join(append([]string{hook.Command}, hook.Args...), " ")
		// An asynchronous hook of Codex can't give its finding in time.
		if line != "af kb check --format hook"+row.wrapper || hook.Timeout != 15 || hook.Async {
			t.Errorf("%s: hook: %+v", row.file, hook)
		}

		args := strings.Fields(strings.TrimSuffix(line, row.wrapper))

		out := runIn(t, brokenCheckout(t), row.call, args[0], args[1:]...)
		if !strings.Contains(out, row.answer) || !strings.Contains(out, "link.broken") {
			t.Errorf("%s: answer: %s", row.file, out)
		}
	}
}

func TestCodexHookAfterCrash(t *testing.T) {
	t.Parallel()

	_, err := exec.LookPath("sh")
	if err != nil {
		t.Skip(err) // Windows doesn't have this shell.
	}

	command := readHook(t, ".codex/hooks.json", "hooks").Hooks[0].Command

	// A function stands in for an af that crashes.
	shell := exec.CommandContext(t.Context(), "sh")
	shell.Stdin = strings.NewReader("af() { return 2; }\n" + command)

	err = shell.Run()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Errorf("%q with a crashed af: %v, want exit status 1", command, err)
	}
}

// installAsAF puts a copy of af-next, named af, into a folder of its own.
func installAsAF(t *testing.T) string {
	t.Helper()

	binary := testutil.Binary(t, os.Getenv("AF_NEXT_TEST_BINARY"))

	content, err := fs.ReadFile(os.DirFS(filepath.Dir(binary)), filepath.Base(binary))
	if err != nil {
		t.Fatal(err)
	}

	folder := t.TempDir()
	testutil.WriteProgram(t, filepath.Join(folder, "af"+filepath.Ext(binary)), content)

	return folder
}

// readHook returns the group of hooks that a settings file has under key.
func readHook(t *testing.T, file, key string) hookGroup {
	t.Helper()

	data, err := os.ReadFile(testutil.Runfile(t, file))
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
			"pages: Index: {}\nrecords: {}\nrelations: {}\n",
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
