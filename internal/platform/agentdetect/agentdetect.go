// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentdetect says whether an agent runs this program, which one, and what its
// harness says about it. All of that is a claim, which a program can omit or invent.
package agentdetect

import (
	"strings"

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
	Effort, Surface   string
}

// Marked reports whether the environment has a variable that agents set. Commands ask
// it before they choose a format or ask a question, so an inherited variable counts too:
// at worst that costs a person a question, while a missed agent would wait at one.
func Marked(getenv func(string) string) bool {
	return getenv("AI_AGENT")+getenv("CLAUDECODE")+getenv("CODEX_THREAD_ID") != ""
}

// Detect finds the nearest parent of this process whose program is a harness, and reads
// the variables of that harness only, because everything below a harness inherits them.
// Without such a parent, it finds no agent.
func Detect(getenv func(string) string) (Agent, bool) {
	return detect(process.Parents(), getenv)
}

func detect(parents []process.Parent, getenv func(string) string) (Agent, bool) {
	for _, parent := range parents {
		for _, name := range parent.Names {
			switch name {
			case "claude":
				return claude(getenv), true
			case "codex":
				return codex(getenv), true
			case "agy":
				return antigravity(getenv), true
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

	// The words of the commit trailers.
	switch effort := getenv("CLAUDE_EFFORT"); effort {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max":
		found.Effort = effort
	}

	return found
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
