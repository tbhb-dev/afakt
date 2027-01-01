// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentdetect

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

const (
	conversation = "0199c1a2-7b3e-4c11-9a4f-2f6d1e8b5c40"
	agyVariable  = "ANTIGRAVITY_CONVERSATION_ID"
	dataVariable = "ANTIGRAVITY_APP_DATA_DIR"
	homeOfCodex  = "CODEX_HOME"
	high         = "high"
)

// soon is a deadline that no busy machine misses.
func soon() time.Time { return time.Now().Add(time.Minute) }

// threadAt returns the UUIDv7 of a thread that starts at this time.
func threadAt(at time.Time) string {
	ms := at.UnixMilli()

	return fmt.Sprintf("%08x-%04x-7000-8000-000000000000", ms>>16, ms&0xffff)
}

func put(t *testing.T, path string, content ...string) {
	t.Helper()

	// The folder comes first, as Go evaluates the arguments from the left.
	err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700),
		os.WriteFile(path, []byte(strings.Join(content, "\n")), 0o600))
	if err != nil {
		t.Fatal(err)
	}
}

// rollout and transcript are the paths of the session files below a harness's folder.
func rollout(home, day, thread string) string {
	return filepath.Join(home, "sessions", day, "rollout-2027-01-01T00-30-00-"+thread+".jsonl")
}

func transcript(data, id string) string {
	return filepath.Join(data, "brain", id, ".system_generated", "logs", "transcript.jsonl")
}

func turn(model, effort string) string {
	return `{"type":"turn_context","payload":{"model":"` + model + `","effort":"` + effort + `"}}`
}

func call(model string) string {
	return `{"tool_calls":[{"name":"run_command"}],"model":"` + model + `"}`
}

// chosen returns the model and effort that detection finds below a harness.
func chosen(t *testing.T, program string, env map[string]string) [2]string {
	t.Helper()

	parents := []process.Parent{{ID: 1, Names: []string{program}}}
	found, _ := detect(parents, func(key string) string { return env[key] }, soon())

	return [2]string{found.Model, found.Effort}
}

// The latest turn counts, and the folder of the thread's day or of one beside it.
func TestCodexRollout(t *testing.T) {
	t.Parallel()

	thread := threadAt(time.Date(2027, 1, 1, 0, 30, 0, 0, time.UTC))
	latest := [2]string{"openai:gpt-new", high}
	filler := strings.Repeat(`{"type":"response_item"}`+"\n", 40_000)

	for day, want := range map[string][2]string{
		"2027/01/01": latest, "2026/12/31": latest, "2027/01/02": latest, "2026/12/30": {},
	} {
		home := t.TempDir()
		put(t, rollout(filepath.Join(home, ".codex"), day, thread), filler,
			turn("gpt-old", "low"), turn("gpt-new", high),
			`{"type":"response_item","payload":{"model":"not-this","effort":"low"}}`,
			"not JSON", `{"type":"turn_context","payload":{"mod`)

		for _, env := range []map[string]string{
			{homeOfCodex: filepath.Join(home, ".codex"), threadKey: thread},
			{"HOME": home, "USERPROFILE": home, threadKey: thread},
		} {
			if got := chosen(t, cxName, env); got != want {
				t.Errorf("in %s, the choice is %q, want %q", day, got, want)
			}
		}
	}
}

// The latest line with a tool call counts, whatever later lines say.
func TestAgyTranscript(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	data := filepath.Join(home, ".gemini", "antigravity-cli")
	put(t, transcript(data, conversation),
		call("gemini-helium-low"), call("claude-opus-5-5-high"),
		`{"type":"PLANNER_RESPONSE","model":"gemini-4-neon-low"}`,
		`{"type":"PLANNER_RESPONSE","tool_calls":[],"model":"gemini-4-neon-low"}`, "not JSON")

	want := [2]string{"anthropic:claude-opus-5-5", high}

	for _, env := range []map[string]string{
		{dataVariable: data, agyVariable: conversation},
		{"HOME": home, "USERPROFILE": home, agyVariable: conversation},
	} {
		if got := chosen(t, "agy", env); got != want {
			t.Errorf("the choice is %q, want %q", got, want)
		}
	}
}

func TestAgyModel(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]used{
		"gemini-4-carbon-low":     {"gcp.gemini:gemini-4-carbon", "low"},
		"gemini-4-neon-medium":    {"gcp.gemini:gemini-4-neon", "medium"},
		"gemini-helium-high":      {"gcp.gemini:gemini-helium", high},
		"gemini-4-hydrogen-xhigh": {"gcp.gemini:gemini-4-hydrogen", "xhigh"},
		"claude-opus-5-5-medium":  {"anthropic:claude-opus-5-5", "medium"},
		"claude-sonnet-5-5-high":  {"anthropic:claude-sonnet-5-5", high},
		"gemini-4-neon-xhigh":     {"gemini-4-neon-xhigh", ""}, // Not in the table.
		"two words":               {"", ""},
	} {
		if got := agyModel(name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}

// Each file gives an agent, without a model and an effort.
func TestNothingToRead(t *testing.T) {
	t.Parallel()

	thread := threadAt(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))

	for program, line := range map[string]string{
		cxName: turn("gpt-new", high), "agy": call("gemini-helium-low"),
	} {
		// The part that's read starts right where this line would be valid on its own.
		cut := "x" + line + "\n"

		for name, content := range map[string]string{
			"an early line": line + "\n" + strings.Repeat("x\n", window),
			"a cut line":    cut + strings.Repeat("y", window-len(cut)+1),
			"not JSON":      line[1:],
			"no file":       "",
			"a blocked way": line, // A file where a folder belongs can't be read as one.
		} {
			home := t.TempDir()
			path := transcript(home, conversation)

			if program == cxName {
				path = rollout(home, "2027/01/01", thread)
			}

			if name == "a blocked way" {
				path = filepath.Dir(path)
			}

			if content != "" {
				put(t, path, content)
			}

			env := map[string]string{
				homeOfCodex: home, threadKey: thread,
				dataVariable: home, agyVariable: conversation,
			}
			if got := chosen(t, program, env); got != [2]string{} {
				t.Errorf("%s with %s gives %q", program, name, got)
			}
		}
	}
}

// Only a UUID goes into a path, so each of these files stays unread. A thread of Codex
// is never a part of one.
func TestOnlyUUIDs(t *testing.T) {
	t.Parallel()

	for _, given := range []string{
		"..", "../outside", "a/b", "{" + conversation + "}",
		strings.ReplaceAll(conversation, "-", ""),
	} {
		data := t.TempDir()
		put(t, transcript(data, given), call("gemini-helium-low"))

		env := map[string]string{dataVariable: data, agyVariable: given}
		if got := chosen(t, "agy", env); got != [2]string{} {
			t.Errorf("with the conversation %q, the choice is %q", given, got)
		}
	}
}

// A file that takes too long, or a fault in reading it, costs the model and effort only.
func TestInTime(t *testing.T) {
	t.Parallel()

	agent := Agent{cxName, one, "", "", "", ""}

	for name, read := range map[string]func(func(string) string) used{
		"slow":  func(func(string) string) used { select {} },
		"panic": func(func(string) string) used { panic("a test") },
	} {
		if got := inTime(agent, time.Now().Add(patience), nil, read); got != agent {
			t.Errorf("with a %s reader, the agent is %+v", name, got)
		}
	}
}
