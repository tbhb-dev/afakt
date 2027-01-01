// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package attribution shows the requester and any claimed session of a launch.
package attribution

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"go.tbhb.dev/afakt/internal/platform/cli"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

// Print shows the verified requester followed by the claimed agent. With no
// agent claims to show, it writes nothing.
func Print(out io.Writer, requester *string, claims *[]wire.AgentRequesterClaim) error {
	if claims == nil {
		return nil
	}

	harness, session := agentFields(*claims)

	if harness == "" && session == "" {
		return nil
	}

	actor := "the operator"
	if requester != nil && *requester != "" {
		actor = cli.EscapeASCII(*requester)
	}

	agent := nameOf(harness)
	if session != "" {
		agent += " session " + cli.EscapeASCII(session)
	}

	_, err := fmt.Fprintf(out, "Requested by %s, through %s (claimed).\n", actor, agent)

	return errors.Join(err)
}

// nameOf shows a known harness by its name and escapes any other claim.
func nameOf(harness string) string {
	name, _, _ := strings.Cut(harness, ":")

	switch name {
	case "codex":
		return "Codex"
	case "claude-code":
		return "Claude Code"
	case "antigravity":
		return "Antigravity"
	case "":
		return "an agent"
	default:
		return cli.EscapeASCII(harness)
	}
}

func agentFields(claims []wire.AgentRequesterClaim) (string, string) {
	var harness, session string

	for _, claim := range claims {
		switch claim.Name {
		case "agent.harness":
			harness = claim.Value
		case "agent.session":
			session = claim.Value
		}
	}

	return harness, session
}
