// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/platform/agentheader"
)

// The same change with no claims, a malformed header, or someone else's made-up
// agent succeeds. The log keeps only usable claims, and leaves the actor alone.
func checkClaims(t *testing.T, env world) {
	t.Helper()

	const tooLong = 129

	record := created(audit.Change)

	logger, err := audit.NewRegistry(env.log).Logger(record.Action)
	if err != nil || logger == nil {
		t.Fatal(err)

		return
	}

	client := agentheader.WithRequest(
		t.Context(),
		agentheader.Client,
		"harness=codex;session=example-session;subagent=child;model=openai:sample;effort=high;surface=cli",
	)
	bad := agentheader.WithRequest(t.Context(), agentheader.Client,
		"harness="+strings.Repeat("x", tooLong)+";session=bad,value;actor=impostor")
	guest := agentheader.WithRequest(
		t.Context(),
		agentheader.Guest,
		"harness=antigravity;source=client",
	)

	for _, ctx := range []context.Context{t.Context(), bad, client, guest} {
		must(t, env.caller.InTx(ctx, func(ctx context.Context) error {
			env.change(ctx, t)

			return logger.Log(ctx, record)
		}))
	}

	wantClient := record
	wantClient.Claims = clientClaims()

	wantGuest := record
	wantGuest.Claims = []agentheader.Claim{
		{Name: "agent.harness", Value: "antigravity", Source: agentheader.Guest},
	}

	want := []audit.Record{record, record, wantClient, wantGuest}
	env.left(t, len(want), want...)

	for _, saved := range env.records(t) {
		if len(saved.Claims) > 0 {
			t.Logf("audit record %+v", saved)
		}
	}
}

func clientClaims() []agentheader.Claim {
	return []agentheader.Claim{
		{Name: "agent.harness", Value: "codex", Source: agentheader.Client},
		{Name: "agent.session", Value: "example-session", Source: agentheader.Client},
		{Name: "agent.subagent", Value: "child", Source: agentheader.Client},
		{Name: "agent.model", Value: "openai:sample", Source: agentheader.Client},
		{Name: "agent.effort", Value: "high", Source: agentheader.Client},
		{Name: "agent.surface", Value: "cli", Source: agentheader.Client},
		{
			Name:   "agent.session_hash",
			Value:  "sha-256-64:e43a48a0bbd65fcb",
			Source: agentheader.Client,
		},
		{
			Name:   "agent.subagent_hash",
			Value:  "sha-256-64:ddc9e669194254ce",
			Source: agentheader.Client,
		},
	}
}
