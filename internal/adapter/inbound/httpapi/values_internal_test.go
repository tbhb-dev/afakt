// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Each map has a key for every value of its type in the domain, or the exhaustive linter
// refuses it.

// sends checks the value that the server sends for a word of the domain, and that the
// client gets the word back from it, because it reads each value with [serverv1.Word].
func sends[T ~string](t *testing.T, domain T, got, want string) {
	t.Helper()

	back, err := serverv1.Word(got)
	// A withdrawn start shows as one that waits.
	lost := string(domain) == string(workload.StartWithdrawn)

	if got != want || err != nil || !lost && back != string(domain) {
		t.Errorf("%s: got %q, want %q, and the client reads %q, %v", domain, got, want, back, err)
	}
}

func TestStartValues(t *testing.T) {
	t.Parallel()

	for state, want := range map[workload.StartState]string{
		workload.StartHeld: "Held", workload.StartReserved: "Reserved",
		workload.StartWaiting:   string(serverv1.WorkloadStartStateWaiting),
		workload.StartWithdrawn: string(serverv1.WorkloadStartStateWaiting),
		workload.StartClaimed:   "Claimed", workload.StartEnded: "Ended",
	} {
		var start workload.Start

		start.State = state
		sends(t, state, string(startView(start).State), want)
	}

	for outcome, want := range map[workload.Outcome]string{
		workload.Succeeded: "Succeeded", workload.Failed: "Failed",
		workload.Stopped: "Stopped", workload.StartLost: "Lost",
	} {
		var start workload.Start

		start.Outcome = outcome
		view := startView(start)

		if view.Outcome == nil || !view.Outcome.Valid() {
			t.Errorf("%s: got %v", outcome, view.Outcome)
		} else {
			sends(t, outcome, string(*view.Outcome), want)
		}
	}
}

func TestStreamValues(t *testing.T) {
	t.Parallel()

	whole, part := int64(1), int64(2)

	for state, row := range map[workload.StreamState]struct {
		output workload.Output
		want   string
	}{
		workload.StreamOpen:     {workload.Output{Size: 0, Expected: nil, Missing: false, Sealed: false}, "Open"},
		workload.StreamComplete: {workload.Output{Size: 1, Expected: &whole, Missing: false, Sealed: true}, "Complete"},
		workload.StreamEmpty:    {workload.Output{Size: 0, Expected: new(int64), Missing: false, Sealed: true}, "Empty"},
		workload.StreamMissing:  {workload.Output{Size: 1, Expected: &part, Missing: false, Sealed: true}, "Missing"},
	} {
		var start workload.Start

		start.Stdout, start.Stderr = row.output, row.output
		view := startView(start)

		sends(t, state, string(view.Stdout), row.want)
		sends(t, state, string(view.Stderr), row.want)
	}
}

func TestWorkloadValues(t *testing.T) {
	t.Parallel()

	// The workload's own view has the same states as a worker's list, and two more.
	for state, want := range map[workload.State]string{
		workload.Waiting: "Waiting", workload.Provisioning: "Provisioning",
		workload.Created: "Created", workload.Running: "Running", workload.Exited: "Exited",
		workload.Terminating: "Terminating", workload.Terminated: "Terminated",
		workload.Quarantined: "Quarantined", workload.Lost: "Lost",
	} {
		held := heldBody(worker.Held{Total: 1, Workloads: []worker.HeldWorkload{
			{ID: "workload_1", Name: "", State: string(state)},
		}})
		sends(t, state, string(held.Items[0].State), want)

		if !serverv1.WorkloadState(want).Valid() {
			t.Errorf("%s isn't in the schema's list", want)
		}
	}

	for status, want := range map[string]serverv1.WorkerConditionStatus{
		worker.ReadyTrue: "True", worker.ReadyFalse: "False", worker.ReadyUnknown: "Unknown",
	} {
		var one workers.Worker

		one.Ready.Status = status
		got := workerBody(one).Status.Conditions[0].Status

		sends(t, status, string(got), string(want))

		if !got.Valid() {
			t.Errorf("%s isn't in the schema's list", got)
		}
	}
}

func TestProfileValues(t *testing.T) {
	t.Parallel()

	for state, want := range map[llmprofile.State]string{
		llmprofile.StateReady: "Ready", llmprofile.StateNotLoaded: "NotLoaded",
		llmprofile.StateUnavailable:   "Unavailable",
		llmprofile.StateNeedsRotation: "NeedsRotation",
		llmprofile.StateSecretDeleted: "SecretDeleted",
	} {
		var view llmprofile.View

		view.State = state
		got := profileBody(view).State

		sends(t, state, string(got), want)

		if !got.Valid() {
			t.Errorf("%s isn't in the schema's list", got)
		}
	}

	for reason, want := range map[llmprofile.Reason]string{
		llmprofile.ReasonSecretStoreLocked:      "SecretStoreLocked",
		llmprofile.ReasonSecretStoreDenied:      "SecretStoreDenied",
		llmprofile.ReasonSecretStoreUnanswered:  "SecretStoreUnanswered",
		llmprofile.ReasonSecretStoreUnavailable: "SecretStoreUnavailable",
		llmprofile.ReasonAuditUnavailable:       "AuditUnavailable",
		llmprofile.ReasonSecretNeedsRotation:    "SecretNeedsRotation",
		llmprofile.ReasonSecretMissing:          "SecretMissing",
		llmprofile.ReasonSecretDeleted:          "SecretDeleted",
		llmprofile.ReasonSecretRefused:          "SecretRefused",
	} {
		var view llmprofile.View

		view.Reason = reason
		body := profileBody(view)

		if body.StateReason == nil || !body.StateReason.Valid() {
			t.Errorf("%s: got %v", reason, body.StateReason)
		} else {
			sends(t, reason, string(*body.StateReason), want)
		}
	}
}

func TestSecretValues(t *testing.T) {
	t.Parallel()

	for state, want := range map[secret.State]string{
		secret.Ready: "Ready", secret.Unchecked: "Unchecked",
		secret.NeedsRotation: "NeedsRotation", secret.Missing: "Missing",
		secret.Deleted: "Deleted",
	} {
		var record secret.Secret

		record.State = state
		sends(t, state, secretBody(record).State, want)
	}

	for expiry, want := range map[secret.Expiry]string{
		secret.ExpiryExact: "Exact", secret.ExpiryEstimated: "Estimated",
		secret.ExpiryUnknown: "Unknown", secret.ExpiryNone: "None",
	} {
		var record secret.Secret

		record.Expiry = expiry
		sends(t, expiry, secretBody(record).Expiry, want)
	}
}

// A code that the client turns into a word has to be what the API writes for that word,
// so that the commands compare the word that they did before.
func TestErrorCodes(t *testing.T) {
	t.Parallel()

	for _, problem := range secretProblems {
		word, err := serverv1.Word(problem.code)
		if err != nil || serverv1.Value(word) != problem.code {
			t.Errorf("%q doesn't come back: %q, %v", problem.code, word, err)
		}
	}
}
