// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentdetect

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// The words that several cases repeat.
const (
	ccName, cxName     = "claude", "codex"
	bare               = "claude-code" // The harness without a version.
	aiKey, one         = "AI_AGENT", "one"
	rootKey, threadKey = "CODEX_SESSION_ID", "CODEX_THREAD_ID"
)

// values is what a harness's variables hold, and what the agent then is.
type values struct {
	program string
	env     map[string]string
	want    Agent
}

// holds reads each case's variables below its program, with a shell in between.
func holds(t *testing.T, cases map[string]values) {
	t.Helper()

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			parents := []process.Parent{{ID: 2, Names: []string{"bash"}}, {ID: 1, Names: []string{
				"1.2.3", test.program,
			}}}

			got, found := detect(parents, func(key string) string { return test.env[key] }, soon())
			if !found || got != test.want {
				t.Errorf("detect = %+v, %t, want %+v", got, found, test.want)
			}
		})
	}
}

func TestGiven(t *testing.T) {
	t.Parallel()

	holds(t, map[string]values{
		"no variables": {ccName, nil, Agent{bare, "", "", "", "", ""}},
		"a version and an effort": {ccName, map[string]string{
			"CLAUDE_EFFORT": "max", aiKey: "claude-code_2_agent",
		}, Agent{bare + ":2", "", "", "", "max", ""}},
		"a thread below the session": {
			cxName,
			map[string]string{rootKey: one, threadKey: "two"},
			Agent{cxName, one, "two", "", "", ""},
		},
		"the thread is the session": {
			cxName,
			map[string]string{rootKey: one, threadKey: one},
			Agent{cxName, one, "", "", "", ""},
		},
		"the conversation is the root": {"agy", map[string]string{
			"ANTIGRAVITY_ROOT_CONVERSATION_ID": one, "ANTIGRAVITY_CONVERSATION_ID": one,
		}, Agent{"antigravity", one, "", "", "", ""}},
	})
}

func TestLeftOut(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("v", 128)

	holds(t, map[string]values{
		"the limit": {
			ccName,
			map[string]string{"CLAUDE_CODE_SESSION_ID": long},
			Agent{bare, long, "", "", "", ""},
		},
		"past the limits": {ccName, map[string]string{
			"CLAUDE_CODE_SESSION_ID": long + "v", "CLAUDE_CODE_ENTRYPOINT": "a;b",
			"CLAUDE_EFFORT": "huge", aiKey: "claude-code_two_agent",
		}, Agent{bare, "", "", "", "", ""}},
		"another harness's AI_AGENT": {
			ccName,
			map[string]string{aiKey: "2-1-346_agent"},
			Agent{bare, "", "", "", "", ""},
		},
		"a comma and a space": {cxName, map[string]string{
			"CODEX_VERSION": "1,2", rootKey: "a b",
		}, Agent{cxName, "", "", "", "", ""}},
		"a thread outside ASCII": {
			cxName,
			map[string]string{rootKey: one, threadKey: "é"},
			Agent{cxName, one, "", "", "", ""},
		},
		"a version that makes the harness too long": {
			cxName,
			map[string]string{"CODEX_VERSION": long},
			Agent{cxName, "", "", "", "", ""},
		},
		"a thread without a session": {
			cxName,
			map[string]string{threadKey: one},
			Agent{cxName, "", "", "", "", ""},
		},
	})
}

// A plain terminal, or a walk that saw nothing, with the variables of a harness.
func TestNoHarness(t *testing.T) {
	t.Parallel()

	for _, parents := range [][]process.Parent{
		nil,
		{{ID: 1, Names: []string{"bash"}}},
		// Only whole names count.
		{{ID: 1, Names: []string{"claude-something", "codex-code-mode-host", "agy-egress"}}},
	} {
		if got, found := detect(parents, func(string) string { return one }, soon()); found {
			t.Errorf("detect(%+v) = %+v, want no agent", parents, got)
		}
	}
}
