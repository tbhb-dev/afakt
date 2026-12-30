// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var errOther = errors.New("not denied")

type refusalCase struct {
	rule string
	err  error
}

type ruleModel struct {
	seen map[refusedTarget]bool
	full bool
}

// deniedAs returns the refusal of an address of this kind.
func deniedAs(kind string) error {
	return denial{rule: kind, error: fmt.Errorf("%w: 192.0.2.1 is a %s", errDenied, kind)}
}

var errDenied = errors.New("refused by the egress rules")

// denial is a refusal of the egress rules, as a public dialer returns one.
type denial struct {
	error

	rule string
}

func (d denial) DeniedRule() string { return d.rule }
func (d denial) Unwrap() error      { return d.error }

// TestRefusalsKeepTheRule checks that the first refusal of each target under a
// rule logs that rule, repeats stay silent, target 1,001 logs once that the
// rule's list is full, and a full rule never hides another rule's refusals.
func TestRefusalsKeepTheRule(t *testing.T) {
	t.Parallel()

	cases := []refusalCase{
		{"private address", deniedAs("private address")},
		{"loopback address", deniedAs("loopback address")},
		{
			internalRule,
			denial{
				rule:  "",
				error: fmt.Errorf("%w: api.afakt.internal port 443 is an internal name", errDenied),
			},
		},
	}

	rapid.Check(t, func(run *rapid.T) {
		var buf bytes.Buffer

		log := newRefusals(slog.New(slog.NewTextHandler(&buf, nil)))
		model := make(map[string]*ruleModel, len(cases))

		if log.record(t.Context(), "example.com", 443, errOther) || buf.Len() != 0 {
			run.Fatalf("non-denied error logged %q", buf.String())
		}

		for range rapid.IntRange(1, 3).Draw(run, "bursts") {
			pick := cases[rapid.IntRange(0, len(cases)-1).Draw(run, "rule")]
			playBurst(t, run, log, &buf, model, pick)
		}
	})
}

func playBurst(
	t *testing.T,
	run *rapid.T,
	log *refusals,
	buf *bytes.Buffer,
	model map[string]*ruleModel,
	pick refusalCase,
) {
	t.Helper()

	size := rapid.OneOf(
		rapid.IntRange(1, 15),
		rapid.IntRange(maxRefused-2, maxRefused+3),
		rapid.IntRange(1, 1500),
	).Draw(run, "size")
	repeat := rapid.Bool().Draw(run, "repeat")

	state := model[pick.rule]
	if state == nil {
		state = &ruleModel{seen: make(map[refusedTarget]bool), full: false}
		model[pick.rule] = state
	}

	for i := range size {
		name := fmt.Sprintf("h%d.example", i)
		port := uint16(443)

		if repeat && i > 0 {
			name = fmt.Sprintf("h%d.example", i/2)
		}

		buf.Reset()

		got := log.record(t.Context(), name, port, pick.err)
		checkRefusalLine(run, state, pick, name, port, got, buf.String())
	}
}

func checkRefusalLine(
	run *rapid.T,
	state *ruleModel,
	pick refusalCase,
	name string,
	port uint16,
	handled bool,
	line string,
) {
	run.Helper()

	if !handled {
		run.Fatalf("%s: expected handled=true", pick.rule)
	}

	target := refusedTarget{name: name, port: port}

	switch {
	case state.full || state.seen[target]:
		if line != "" {
			run.Fatalf("%s %s: unexpected line %q", pick.rule, name, line)
		}
	case len(state.seen) >= maxRefused:
		state.full = true
		wantRule := fmt.Sprintf("rule=%q", pick.rule)

		if !strings.Contains(line, fullMsg) || !strings.Contains(line, wantRule) {
			run.Fatalf("%s %s: got %q, want full line with %s", pick.rule, name, line, wantRule)
		}
	default:
		state.seen[target] = true

		if missing := missingRefusalAttr(line, pick.rule, name, port); missing != "" {
			run.Fatalf("%s:%d log %q missing %q", name, port, line, missing)
		}
	}
}

func missingRefusalAttr(line, rule, name string, port uint16) string {
	want := []string{
		refusedMsg,
		"name=" + name,
		fmt.Sprintf("port=%d", port),
		"protocol=tcp",
		fmt.Sprintf("rule=%q", rule),
		"reason=",
	}

	for _, part := range want {
		if !strings.Contains(line, part) {
			return part
		}
	}

	return ""
}
