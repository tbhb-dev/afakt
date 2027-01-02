// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"log/slog"
	"regexp"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
)

// presence is what the collector gets of a value that stays on the server's computer.
const presence = "[present]"

// harnessForm is a harness of the commit trailers, with its version if that's one.
var harnessForm = regexp.MustCompile(
	`^(claude-code|codex|antigravity)(:[0-9]+(\.[0-9]+)*(-(alpha|beta|rc)(\.[0-9]+)?)?)?$`,
)

// claimed is a value that a caller sent. The server's own log has it as it is, and the
// collector gets exported in its place.
type claimed struct{ value, exported string }

func (c claimed) MarshalText() ([]byte, error) { return []byte(c.value), nil }

// Exported is what the collector gets.
func (c claimed) Exported() string { return c.exported }

// agentAttrs returns the fields of the log line for claims, with no field for an empty
// one. The collector gets the values that are of a fixed list or a version, and the
// hashes. Of other text, which somebody chose, it only gets that it's there.
func agentAttrs(claims agentheader.Claims) []slog.Attr {
	var attrs []slog.Attr

	add := func(key, value, exported string) {
		if value != "" {
			attrs = append(attrs, slog.Any("agent."+key, claimed{value: value, exported: exported}))
		}
	}

	harness := presence
	if harnessForm.MatchString(claims.Harness) {
		harness = claims.Harness
	}

	add("harness", claims.Harness, harness)
	session, subagent := agentheader.HashID(claims.Session), agentheader.HashID(claims.Subagent)
	add("session", claims.Session, presence)
	add("session_hash", session, session)
	add("subagent", claims.Subagent, presence)
	add("subagent_hash", subagent, subagent)
	add("model", claims.Model, presence)
	add("effort", claims.Effort, claims.Effort) // Parse takes only the words of a list.
	add("surface", claims.Surface, presence)

	return attrs
}
