// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import "testing"

func TestMarked(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]bool{
		"AI_AGENT": true, "CLAUDECODE": true, "CODEX_THREAD_ID": true,
		"CLAUDE_CODE_SESSION_ID": false, "TERM": false,
	} {
		got := marked(func(name string) string {
			return map[string]string{key: "1"}[name]
		})
		if got != want {
			t.Errorf("with %s, marked = %t, want %t", key, got, want)
		}
	}
}
