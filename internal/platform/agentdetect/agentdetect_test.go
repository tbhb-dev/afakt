// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentdetect_test

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/agentdetect"
)

const linked = "AFAKT_TEST_LINK"

const codexName = "codex"

// TestMain is also each program of a chain: it starts the next one that its arguments
// name, and the last one prints the agent that it finds.
func TestMain(m *testing.M) {
	if os.Getenv(linked) == "" {
		os.Exit(m.Run())
	}

	var err error

	if len(os.Args) == 1 {
		agent, _ := agentdetect.Detect(os.Getenv)
		err = gob.NewEncoder(os.Stdout).Encode(agent)
	} else {
		child := new(exec.Cmd)
		child.Path, child.Args = os.Args[1], os.Args[1:]
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		err = child.Run()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// programs writes a copy of this test under each name, and returns their paths.
func programs(t *testing.T, names ...string) map[string]string {
	t.Helper()

	self, err := os.Executable()
	check(t, err)

	content, err := os.ReadFile(filepath.Clean(self))
	check(t, err)

	folder, paths := t.TempDir(), map[string]string{}
	// Only Windows needs a suffix. Any other one would be part of the program's name.
	suffix := filepath.Ext(self)
	if suffix != ".exe" {
		suffix = ""
	}

	root, err := os.OpenRoot(folder)
	check(t, err)

	// A program that starts meanwhile would keep a file open for writing, and then
	// Linux can refuse to run it: "text file busy".
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	for _, name := range names {
		file := name + suffix
		paths[name] = filepath.Join(folder, file)
		check(t, root.WriteFile(file, content, 0o700))
	}

	check(t, root.Close())

	return paths
}

// below runs the programs, one from the next, and returns what this test finds there.
func below(t *testing.T, env []string, program string, rest []string) agentdetect.Agent {
	t.Helper()

	self, err := os.Executable()
	check(t, err)

	child := exec.CommandContext(t.Context(), program)
	child.Args = append(append(child.Args, rest...), self)
	child.Env = env

	var said bytes.Buffer

	child.Stderr = &said

	out, err := child.Output()
	check(t, err)

	if said.Len() > 0 {
		t.Errorf("below %s, the programs say %q", filepath.Base(program), said.String())
	}

	var found agentdetect.Agent

	check(t, gob.NewDecoder(bytes.NewReader(out)).Decode(&found))

	return found
}

// Every program inherits the variables of all three harnesses. Each chain has one: a
// chain without would find a harness that runs this test.
func TestDetect(t *testing.T) {
	t.Parallel()

	claude := agentdetect.Agent{
		Harness: "claude-code:2.1.346", Session: "c-root", Subagent: "",
		Model: "", Effort: "high", Surface: "cli",
	}
	codex := agentdetect.Agent{
		Harness: "codex:0.180.0", Session: "x-root", Subagent: "x-thread",
		Model: "", Effort: "", Surface: "",
	}
	agy := agentdetect.Agent{
		Harness: "antigravity:1.6.7", Session: "a-root", Subagent: "a-child",
		Model: "", Effort: "", Surface: "",
	}

	paths := programs(t, "claude", "codex", "agy", "sh", "codex-code-mode-host", "agy-egress")

	variables := append(os.Environ(), linked+"=1",
		"AI_AGENT=claude-code_2-1-346_agent", "CLAUDE_CODE_SESSION_ID=c-root",
		"CLAUDE_EFFORT=high", "CLAUDE_CODE_ENTRYPOINT=cli",
		"CODEX_VERSION=0.180.0", "CODEX_SESSION_ID=x-root", "CODEX_THREAD_ID=x-thread",
		"ANTIGRAVITY_LS_VERSION=cli-1.6.7", "ANTIGRAVITY_ROOT_CONVERSATION_ID=a-root",
		"ANTIGRAVITY_CONVERSATION_ID=a-child")

	for chain, want := range map[string]agentdetect.Agent{
		"claude": claude,
		"codex":  codex,
		"agy":    agy,
		// The nearest harness decides, in both orders.
		"claude codex":     codex,
		"codex claude":     claude,
		"claude agy":       agy,
		"agy claude":       claude,
		"codex agy":        agy,
		"agy codex":        codex,
		"claude codex agy": agy,
		"codex sh":         codex,
		// Only whole names count.
		"claude codex-code-mode-host agy-egress": claude,
	} {
		t.Run(chain, func(t *testing.T) {
			t.Parallel()

			var args []string
			for name := range strings.FieldsSeq(chain) {
				args = append(args, paths[name])
			}

			if got := below(t, variables, args[0], args[1:]); got != want {
				t.Errorf("below %s, the agent is %+v, want %+v", chain, got, want)
			}
		})
	}
}

// Detect reads the model and effort from a session file, and nothing else of the file
// is in a value, an error or a log line.
func TestDetectReadsSessionFiles(t *testing.T) {
	t.Parallel()

	const thread = "01a2ce8b-d400-7000-8000-000000000000" // One that started on 2027-01-01.

	home, codex := t.TempDir(), programs(t, codexName)[codexName]
	file := filepath.Join(home, "sessions", "2027", "01", "01", "rollout-"+thread+".jsonl")
	content := `{"type":"turn_context","payload":{"model":"m","effort":"low","x":"secret"}}` +
		"\n" + `{"content":"a secret prompt`

	check(t, os.MkdirAll(filepath.Dir(file), 0o700))
	check(t, os.WriteFile(file, []byte(content), 0o600))

	variables := append(os.Environ(), linked+"=1", "CODEX_HOME="+home, "CODEX_THREAD_ID="+thread)

	var got agentdetect.Agent

	// A busy machine can miss the time that a file has.
	for tries := 0; got.Model == "" && tries < 20; tries++ {
		got = below(t, variables, codex, nil)
	}

	if got.Model != "openai:m" || got.Effort != "low" ||
		strings.Contains(fmt.Sprint(got), "secret") {
		t.Errorf("below codex, the agent is %+v", got)
	}
}

// Whatever runs this test, Detect reads nothing but what it's given.
func TestDetectWithoutVariables(t *testing.T) {
	t.Parallel()

	got, _ := agentdetect.Detect(func(string) string { return "" })
	if got.Session+got.Subagent+got.Effort+got.Surface != "" {
		t.Errorf("without variables, the agent is %+v", got)
	}
}

func check(t *testing.T, err error) {
	t.Helper()

	if !errors.Is(err, nil) {
		t.Fatal(err)
	}
}
