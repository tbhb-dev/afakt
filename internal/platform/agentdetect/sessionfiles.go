// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentdetect

import (
	"bytes"
	"encoding/binary"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

const (
	// patience is how long after its start [Detect] waits for a session file. It's below
	// the 50 ms of all detection, so that a slow file costs the model and the effort only.
	patience = 40 * time.Millisecond
	// window is how much of the end of a session file is read.
	window = 256 << 10
	// afterTime is how many bits of a UUIDv7 are in its first eight bytes after the time.
	afterTime = 16
	// usual are the efforts that most of agy's models come in.
	usual = "low medium high"
)

// used is all that leaves this package from a session file, which holds the prompts and
// answers of a person's session. No error or log line says what a file holds.
type used struct{ model, effort string }

// inTime adds to found what read gets by the deadline.
func inTime(found Agent, deadline time.Time, getenv func(string) string,
	read func(func(string) string) used,
) Agent {
	answer := make(chan used, 1)

	go func() {
		// A panic's value can hold text of the file, so it's dropped.
		defer func() { _ = recover() }()

		answer <- read(getenv)
	}()

	select {
	case got := <-answer:
		found.Model, found.Effort = got.model, got.effort
	case <-time.After(time.Until(deadline)):
	}

	return found
}

// codexUsed reads the latest turn_context of the thread's rollout file.
func codexUsed(getenv func(string) string) used {
	thread := getenv("CODEX_THREAD_ID")
	home := folder(getenv, "CODEX_HOME", ".codex")

	// A UUIDv7 starts with the time of its making, in milliseconds.
	id, ok := parseID(thread)
	if !ok || id[6]>>4 != 7 || home == "" {
		return used{"", ""}
	}

	started := time.UnixMilli(int64(binary.BigEndian.Uint64(id[:8]) >> afterTime)).UTC()

	// Codex names the folders after the local day, which can be one off the UTC day.
	for _, days := range []int{0, -1, 1} {
		day := filepath.Join(home, "sessions", started.AddDate(0, 0, days).Format("2006/01/02"))
		entries, _ := os.ReadDir(day)

		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, "rollout-") && strings.HasSuffix(name, thread+".jsonl") {
				return lastTurn(filepath.Join(day, name))
			}
		}
	}

	return used{"", ""}
}

func lastTurn(path string) used {
	for _, line := range lastLines(path) {
		var turn struct {
			Type string `json:"type"`
			// Any type, so that a new one doesn't bring back an older turn.
			Payload map[string]any `json:"payload"`
		}

		if json.Unmarshal(line, &turn) != nil || turn.Type != "turn_context" {
			continue
		}

		model, _ := turn.Payload["model"].(string)
		effort, _ := turn.Payload["effort"].(string)

		if model = value(model); model != "" {
			model = value("openai:" + model)
		}

		return used{model, effortWord(effort)}
	}

	return used{"", ""}
}

// agyUsed reads the model of the latest tool call in the conversation's transcript.
func agyUsed(getenv func(string) string) used {
	conversation := getenv("ANTIGRAVITY_CONVERSATION_ID")
	data := folder(getenv, "ANTIGRAVITY_APP_DATA_DIR", ".gemini", "antigravity-cli")

	if _, ok := parseID(conversation); !ok || data == "" {
		return used{"", ""}
	}

	path := filepath.Join(data, "brain", conversation,
		".system_generated", "logs", "transcript.jsonl")

	for _, line := range lastLines(path) {
		var step map[string]any

		if json.Unmarshal(line, &step) != nil {
			continue
		}

		if calls, _ := step["tool_calls"].([]any); len(calls) == 0 {
			continue
		}

		name, _ := step["model"].(string)

		return agyModel(name)
	}

	return used{"", ""}
}

// agyModel says what a name of agy stands for. It knows these names only, and never
// cuts another one by a pattern: that one goes out whole, without an effort.
func agyModel(name string) used {
	for _, known := range []struct{ provider, models, efforts string }{
		{"gcp.gemini:", "gemini-4-carbon gemini-4-neon gemini-helium", usual},
		{"gcp.gemini:", "gemini-4-hydrogen", usual + " xhigh"},
		{"anthropic:", "claude-opus-5-5 claude-sonnet-5-5", usual},
	} {
		for model := range strings.FieldsSeq(known.models) {
			for effort := range strings.FieldsSeq(known.efforts) {
				if name == model+"-"+effort {
					return used{known.provider + model, effort}
				}
			}
		}
	}

	return used{value(name), ""}
}

// folder returns the folder that the variable names, or else the one with these names
// below the home folder. A path that isn't absolute gives none.
func folder(getenv func(string) string, variable string, names ...string) string {
	path := getenv(variable)
	if home := folders.Home(getenv); path == "" && home != "" {
		path = filepath.Join(append([]string{home}, names...)...)
	}

	if filepath.IsAbs(path) {
		return path
	}

	return ""
}

// parseID reads an ID in the usual form of a UUID. Only such an ID goes into a path.
func parseID(text string) (uuid.UUID, bool) {
	id, err := uuid.Parse(text)

	return id, err == nil && len(text) == len(id.String())
}

// lastLines returns the lines in the last 256 KiB of a file, the latest first, without
// the one that the start of that part may cut. A file that can't be read has none.
func lastLines(path string) [][]byte {
	// Opening a pipe would wait for a writer.
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}

	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil
	}

	defer func() { _ = file.Close() }()

	start := max(info.Size()-window, 0)

	end, err := io.ReadAll(io.NewSectionReader(file, start, window))
	if err != nil {
		return nil
	}

	lines := bytes.Split(end, []byte("\n"))
	if start > 0 {
		lines = lines[1:]
	}

	slices.Reverse(lines)

	return lines
}
