// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentheader_test

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
)

const harness = "codex"

func TestHashID(t *testing.T) {
	t.Parallel()

	for agentID, want := range map[string]string{
		"":                                     "",
		"0199c1a2-7b3e-7c11-9a4f-2f6d1e8b5c40": "sha-256-64:e1f0928cbe964ec6",
		"child":                                "sha-256-64:ddc9e669194254ce",
	} {
		if got := agentheader.HashID(agentID); got != want {
			t.Errorf("HashID(%q) = %q, want %q", agentID, got, want)
		}
	}
}

// The header has the form of the example of RFC 0027.
func TestFormatAndParse(t *testing.T) {
	t.Parallel()

	claims := agentheader.Claims{
		Harness:  "claude-code:2.1.358",
		Session:  "0199c1a2-7b3e-7c11-9a4f-2f6d1e8b5c40",
		Subagent: "child", Model: "anthropic:claude", Effort: "high", Surface: "cli",
	}
	want := "harness=claude-code:2.1.358;session=0199c1a2-7b3e-7c11-9a4f-2f6d1e8b5c40;" +
		"subagent=child;model=anthropic:claude;effort=high;surface=cli"

	got := agentheader.Format(claims)
	if got != want || agentheader.Parse(got) != claims {
		t.Errorf("Format = %q, which reads as %+v", got, agentheader.Parse(got))
	}
}

// Writing drops a value that breaks a limit, and without a harness there's no header.
func TestFormatDrops(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 128)

	for _, bad := range []string{"", long + "a", "a b", "a;b", "a,b", "a\r\nb", "é", "\x7f"} {
		got := agentheader.Format(agentheader.Claims{Harness: harness, Session: bad, Surface: long})
		if want := "harness=codex;surface=" + long; got != want {
			t.Errorf("with the session %q, Format = %q", bad, got)
		}

		got = agentheader.Format(agentheader.Claims{Harness: bad, Session: "s"})
		if got != "" {
			t.Errorf("with the harness %q, Format = %q", bad, got)
		}
	}

	got := agentheader.Format(agentheader.Claims{Harness: harness, Effort: "huge"})
	if got != "harness=codex" {
		t.Errorf("with an effort that isn't a word, Format = %q", got)
	}
}

// Reading takes what it can.
func TestParseSkips(t *testing.T) {
	t.Parallel()

	var none agentheader.Claims

	first := agentheader.Claims{Harness: harness}
	// 1024 bytes in all: the last pair ends at the limit.
	atLimit := "harness=codex;x=" + strings.Repeat("a", 1024-len("harness=codex;x=;surface=cli")) +
		";surface=cli"
	whole := agentheader.Claims{Harness: harness, Surface: "cli"}

	for header, want := range map[string]agentheader.Claims{
		"":                                     none,
		";;=;harness":                          none,
		"harness=;session=a b;effort=huge":     none,
		"Harness=x; session=y;other=z":         none,
		"harness=codex;harness=agy":            first,
		"harness=a,b;harness=codex;x":          first,
		atLimit:                                whole,
		atLimit + ";model=m":                   whole,
		atLimit + "x":                          first, // The limit cuts the surface.
		strings.Repeat("a", 2000):              none,
		"harness=codex;surface=" + "\x00\xff;": first,
	} {
		if got := agentheader.Parse(header); got != want {
			t.Errorf("Parse(%q) = %+v, want %+v", header, got, want)
		}
	}
}

// Whatever a header holds, what's read keeps the limits, and writes and reads the same.
func TestParseAnything(t *testing.T) {
	t.Parallel()

	piece := rapid.OneOf(rapid.String(), rapid.SampledFrom([]string{
		"harness=", "session=", "effort=", "high", ";", "=", ",", "\r\n", "\x80", "a",
		strings.Repeat("b", 200),
	}))

	rapid.Check(t, func(run *rapid.T) {
		header := strings.Join(rapid.SliceOfN(piece, 0, 30).Draw(run, "pieces"), "")
		claims := agentheader.Parse(header)

		for _, value := range []string{
			claims.Harness, claims.Session, claims.Subagent,
			claims.Model, claims.Effort, claims.Surface,
		} {
			refused := func(r rune) bool { return r < '!' || r > '~' || r == ';' || r == ',' }
			if len(value) > 128 || strings.ContainsFunc(value, refused) {
				run.Fatalf("%q gives the value %q", header, value)
			}
		}

		if claims.Harness != "" && agentheader.Parse(agentheader.Format(claims)) != claims {
			run.Fatalf("%+v doesn't survive Format", claims)
		}
	})
}
