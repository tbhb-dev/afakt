// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"testing"

	"pgregory.net/rapid"
)

// admissions is a handler, and what its admission ought to hold.
type admissions struct {
	handler *Handler
	running []call
	closing bool
}

// admit starts a call that the trial draws.
func (a *admissions) admit(trial *rapid.T) {
	spec := ordinary(0)
	spec.id = rapid.SampledFrom([]string{"", "", "", "a", "b"}).Draw(trial, "id")
	spec.health = rapid.IntRange(0, 3).Draw(trial, "health") == 0

	same, ids := 0, map[string]bool{}
	for _, other := range a.running {
		ids[other.id] = true

		if other.health == spec.health {
			same++
		}
	}

	want := !a.closing && same < 16 && (spec.id == "" || !ids[spec.id])

	err := a.handler.admit(spec, func(error) {})
	if (err == nil) != want {
		trial.Fatalf("admitting %+v beside %d alike, closing %t: %v", spec, same, a.closing, err)
	}

	if err == nil {
		a.running = append(a.running, spec)
	}
}

func (a *admissions) admitMany(trial *rapid.T) {
	for range 20 {
		a.admit(trial)
	}
}

func (a *admissions) release(trial *rapid.T) {
	if len(a.running) == 0 {
		trial.Skip("nothing runs")
	}

	at := rapid.IntRange(0, len(a.running)-1).Draw(trial, "at")
	a.handler.release(a.running[at])
	a.running = append(a.running[:at], a.running[at+1:]...)
}

func (a *admissions) shutdown(trial *rapid.T) {
	spec := ordinary(0)
	spec.shutdown = true

	err := a.handler.admit(spec, func(error) {})
	if (err == nil) == a.closing {
		trial.Fatalf("shutdown, closing %t: %v", a.closing, err)
	}

	a.closing = true
}

// Safety: whatever starts and ends, at most 16 calls run at once and 16 of health, no two have one id, and nothing
// starts after a shutdown. A shutdown is never refused as one call too many.
func TestAdmissionHoldsItsLimits(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		handler := new(Handler)
		handler.open = map[string]context.CancelCauseFunc{}
		state := &admissions{handler: handler, running: nil, closing: false}

		trial.Repeat(map[string]func(*rapid.T){
			"admit":      state.admit,
			"admit many": state.admitMany,
			"release":    state.release,
			"shutdown":   state.shutdown,
		})
	})
}
