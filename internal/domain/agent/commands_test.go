// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

func TestCommandRule(t *testing.T) {
	t.Parallel()

	rule := agent.CommandRule{
		Words:          []string{"gh", "api"},
		RefusedOptions: []string{"-f", "--field"},
	}
	for text, want := range map[string]bool{
		"gh": false, "gh pr": false, "gh api": true, "gh api -- -f": true,
		"gh api file -p --foo": true, "gh api -pf": false, "gh api --field=x": false,
	} {
		if rule.Allows(strings.Fields(text)) != want {
			t.Errorf("%q: want allowed %t", text, want)
		}
	}
}
