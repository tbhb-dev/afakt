// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package attribution_test

import (
	"bytes"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/af/agent/attribution"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

func TestClaimedSessionIsOneSafeLine(t *testing.T) {
	t.Parallel()

	const hostile = "\x1b[2J\r\nsecond\u009bH\u202e"

	var out bytes.Buffer

	claims := []wire.AgentRequesterClaim{
		{
			Name:       "agent.session",
			Value:      hostile,
			SourceName: wire.AgentRequesterClaimSourceNameClient,
		},
		{
			Name:       "agent.harness",
			Value:      "codex:1.2",
			SourceName: wire.AgentRequesterClaimSourceNameClient,
		},
	}

	err := attribution.Print(&out, new("uid:501"), &claims)
	got := out.String()

	if err != nil || strings.Count(got, "\n") != 1 ||
		strings.ContainsAny(got, "\x1b\r\u009b\u202e") ||
		!strings.HasPrefix(got, "Requested by uid:501, through Codex session ") ||
		!strings.HasSuffix(got, " (claimed).\n") {
		t.Errorf("got %q, err %v", got, err)
	}
}
