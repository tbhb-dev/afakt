// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

const unknownValue, maxWalkSteps = "unknown", 16

type stateMachine[S ~string] interface {
	~string
	Terminal() bool
	Allows(next S) bool
	Transition(next S) (S, error)
}

func allowRow[S comparable](all []S, allowed ...S) map[S]bool {
	row := make(map[S]bool, len(all))
	for _, state := range all {
		row[state] = slices.Contains(allowed, state)
	}

	return row
}

func checkTransitions[S stateMachine[S]](
	t *testing.T, initial S, states []S, table map[S]map[S]bool, unknownErr, transitionErr error,
) {
	t.Helper()

	if len(table) != len(states) {
		t.Fatalf("table has %d states, want %d", len(table), len(states))
	}

	for _, from := range states {
		row, ok := table[from]
		if !ok || len(row) != len(states) {
			t.Fatalf("state %q missing or incomplete in table", from)
		}

		anyAllowed := false

		for _, target := range states {
			want, exists := row[target]
			if !exists {
				t.Fatalf("target %q missing from row %q", target, from)
			}

			anyAllowed = anyAllowed || want
			checkStep(t, from, target, want, transitionErr)
		}

		if from.Terminal() == anyAllowed {
			t.Errorf("%q.Terminal() = %t, anyAllowed = %t", from, from.Terminal(), anyAllowed)
		}
	}

	checkUnknown(t, initial, unknownErr)
	checkWalk(t, initial, states, table)
}

func checkStep[S stateMachine[S]](t *testing.T, from, target S, want bool, transitionErr error) {
	t.Helper()

	got, err := from.Transition(target)
	if from.Allows(target) != want || want && (err != nil || got != target) ||
		!want && (!errors.Is(err, transitionErr) || got != "") {
		t.Errorf("%q -> %q: got (%q, %v) want=%t", from, target, got, err, want)
	}
}

func checkUnknown[S stateMachine[S]](t *testing.T, valid S, unknownErr error) {
	t.Helper()

	bad := S(unknownValue)
	_, fromErr := bad.Transition(valid)
	_, nextErr := valid.Transition(bad)

	if bad.Terminal() || bad.Allows(valid) || valid.Allows(bad) ||
		!errors.Is(fromErr, unknownErr) || !errors.Is(nextErr, unknownErr) {
		t.Errorf("unknown %q: errs=(%v, %v)", bad, fromErr, nextErr)
	}
}

func checkWalk[S stateMachine[S]](t *testing.T, initial S, states []S, table map[S]map[S]bool) {
	t.Helper()

	rapid.Check(t, func(trial *rapid.T) {
		current := initial
		steps := rapid.SliceOfN(rapid.SampledFrom(states), 1, maxWalkSteps).Draw(trial, "steps")

		for _, target := range steps {
			next, err := current.Transition(target)
			if current.Terminal() && err == nil || (err == nil) != table[current][target] {
				trial.Fatalf("%q -> %q: err=%v", current, target, err)
			}

			if err == nil {
				current = next
			}
		}
	})
}

func checkParse[S ~string](
	t *testing.T, known []S, bad []string, parse func(string) (S, error), unknownErr error,
) {
	t.Helper()

	for _, value := range known {
		checkParsed(t, string(value), true, parse, unknownErr)
	}

	for _, raw := range bad {
		checkParsed(t, raw, false, parse, unknownErr)
	}

	rapid.Check(t, func(trial *rapid.T) {
		raw := rapid.String().Draw(trial, "raw")
		checkParsed(trial, raw, slices.Contains(known, S(raw)), parse, unknownErr)
	})
}

func checkParsed[S ~string](
	check rapid.TB, raw string, known bool, parse func(string) (S, error), unknownErr error,
) {
	check.Helper()

	got, err := parse(raw)
	if known && (err != nil || string(got) != raw) ||
		!known && (!errors.Is(err, unknownErr) || got != "") {
		check.Fatalf("parse(%q) = (%q, %v), known=%t", raw, got, err, known)
	}
}

// Safety: every allowed and refused turn state change matches RFC 0031, any new state
// missing from the table fails the test, and unknown stored states return an error.
func TestTurnRules(t *testing.T) {
	t.Parallel()

	all := domain.TurnStates()
	none := allowRow(all)
	table := map[domain.TurnState]map[domain.TurnState]bool{
		domain.TurnDelivering: allowRow(all, domain.TurnRunning, domain.TurnCancelling,
			domain.TurnCompleted, domain.TurnCancelled, domain.TurnInterrupted, domain.TurnFailed),
		domain.TurnRunning: allowRow(all, domain.TurnCancelling,
			domain.TurnCompleted, domain.TurnCancelled, domain.TurnInterrupted, domain.TurnFailed),
		domain.TurnCancelling: allowRow(all,
			domain.TurnCompleted, domain.TurnCancelled, domain.TurnInterrupted, domain.TurnFailed),
		domain.TurnCompleted: none, domain.TurnCancelled: none,
		domain.TurnInterrupted: none, domain.TurnFailed: none,
	}

	checkTransitions(t, domain.TurnDelivering, all, table,
		domain.ErrUnknownTurnState, domain.ErrTurnTransition)
	checkParse(t, all, []string{"", "Delivering", "queued", unknownValue},
		domain.ParseTurnState, domain.ErrUnknownTurnState)
}
