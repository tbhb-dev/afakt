// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentdetect says whether an agent runs this program, which one, and what its
// harness says about it. All of that is a claim, which a program can omit or invent.
package agentdetect

import (
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// longest is how many characters a value may have.
const longest = 128

// Agent is what [Detect] finds. Each value has the form of the commit trailers, and is
// empty if the harness doesn't give it.
type Agent struct {
	// Harness is claude-code, codex or antigravity, with :VERSION if known.
	Harness string
	// Session is the root session, and Subagent the agent's own ID, if that differs.
	Session, Subagent string
	Model             string
	Effort, Surface   string
}

// Detect finds the nearest parent of this process whose program is a harness, and reads
// the variables of that harness only, because everything below a harness inherits them.
// Without such a parent, it finds no agent. Codex and agy give the model and the effort
// in a file of the session only, which it reads too.
func Detect(getenv func(string) string) (Agent, bool) {
	deadline := time.Now().Add(patience)

	return detect(process.Parents(), getenv, deadline)
}

// detect reads session files until the deadline.
func detect(parents []process.Parent, getenv func(string) string, until time.Time) (Agent, bool) {
	for _, parent := range parents {
		for _, name := range parent.Names {
			switch name {
			case "claude":
				return claude(getenv), true
			case "codex":
				return inTime(codex(getenv), until, getenv, codexUsed), true
			case "agy":
				return inTime(antigravity(getenv), until, getenv, agyUsed), true
			}
		}
	}

	var none Agent

	return none, false
}

func claude(getenv func(string) string) Agent {
	var found Agent

	// AI_AGENT is like claude-code_2-1-346_agent.
	rest, ours := strings.CutPrefix(getenv("AI_AGENT"), "claude-code_")
	version, _, _ := strings.Cut(rest, "_")

	if !ours || strings.Trim(version, "0123456789-") != "" {
		version = ""
	}

	found.Harness = harness("claude-code", strings.ReplaceAll(version, "-", "."))
	found.Session = value(getenv("CLAUDE_CODE_SESSION_ID"))
	found.Surface = value(getenv("CLAUDE_CODE_ENTRYPOINT"))

	found.Effort = effortWord(getenv("CLAUDE_EFFORT"))

	return found
}

// effortWord returns text if it's an effort of the commit trailers, and else nothing.
func effortWord(text string) string {
	switch text {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max":
		return text
	}

	return ""
}

func codex(getenv func(string) string) Agent {
	var found Agent

	found.Harness = harness("codex", getenv("CODEX_VERSION"))
	found.Session = value(getenv("CODEX_SESSION_ID"))
	found.Subagent = subagent(found.Session, getenv("CODEX_THREAD_ID"))

	return found
}

func antigravity(getenv func(string) string) Agent {
	var found Agent

	found.Harness = harness("antigravity",
		strings.TrimPrefix(getenv("ANTIGRAVITY_LS_VERSION"), "cli-"))
	found.Session = value(getenv("ANTIGRAVITY_ROOT_CONVERSATION_ID"))
	found.Subagent = subagent(found.Session, getenv("ANTIGRAVITY_CONVERSATION_ID"))

	return found
}

func harness(name, version string) string {
	if full := value(name + ":" + version); version != "" && full != "" {
		return full
	}

	return name
}

// subagent returns the agent's own ID, if it's known to differ from the session.
func subagent(session, own string) string {
	if session == "" || own == session {
		return ""
	}

	return value(own)
}

// value returns text if it has at most 128 visible ASCII characters, without ; and
// the comma, and nothing otherwise.
func value(text string) string {
	refused := func(r rune) bool { return r < '!' || r > '~' || r == ';' || r == ',' }
	if len(text) > longest || strings.ContainsFunc(text, refused) {
		return ""
	}

	return text
}
