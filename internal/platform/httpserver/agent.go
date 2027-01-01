// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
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

// claimedBy reads what a request's header says about its agent, as fields of the log
// line, on a listener that asks for them. Nothing else reads the claims, so they change
// nothing about the request.
func (s *Server) claimedBy(request *http.Request) []slog.Attr {
	if !s.opts.LogAgent {
		return nil
	}

	return agentAttrs(agentheader.Parse(request.Header.Get(agentheader.Name)))
}

// logAgent writes the request's log line with its claimed fields, once the request is
// over. Without a claim, it writes none.
func (s *Server) logAgent(request *http.Request, claimed []slog.Attr) {
	if len(claimed) == 0 {
		return
	}

	route := request.Pattern // Of the server's own, set while it serves.
	if request.Method == http.MethodConnect {
		route = "" // For CONNECT, the mux can give the caller's path.
	}

	s.log.LogAttrs(request.Context(), slog.LevelInfo, "request",
		append([]slog.Attr{slog.String("route", route)}, claimed...)...)
}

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
	add("session", claims.Session, presence)
	add("session_hash", hashed(claims.Session), hashed(claims.Session))
	add("subagent", claims.Subagent, presence)
	add("subagent_hash", hashed(claims.Subagent), hashed(claims.Subagent))
	add("model", claims.Model, presence)
	add("effort", claims.Effort, claims.Effort) // Parse takes only the words of a list.
	add("surface", claims.Surface, presence)

	return attrs
}

// hashed returns the hash of an ID in the form of a commit trailer, or nothing for none.
func hashed(id string) string {
	if id == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(id))

	return "sha-256-64:" + hex.EncodeToString(sum[:8])
}
