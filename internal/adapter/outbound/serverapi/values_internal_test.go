// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// back checks that what the server sends for each word comes back as that word. The
// server's own tests check what it sends. Each caller's map has a key for every value of
// its type, or the exhaustive linter refuses it.
func back[T, V ~string](
	t *testing.T, words map[T]struct{}, answer func(V) (any, *V),
) {
	t.Helper()

	for word := range words {
		body, value := answer(V(serverv1.Value(word)))

		err := translate(body)
		if err != nil || value == nil || string(*value) != string(word) {
			t.Errorf("%s: got %+v, %v", word, body, err)
		}
	}
}

func TestAnswerValues(t *testing.T) {
	t.Parallel()

	profile := func(state serverv1.LLMProfileState) (any, *serverv1.LLMProfileState) {
		var body serverv1.LLMProfile

		body.State = state

		return &body, &body.State
	}
	// The server's tests walk the domain's lists of these two.
	back(t, map[string]struct{}{
		"ready": {}, "not-loaded": {}, "unavailable": {}, "needs-rotation": {},
		"secret-deleted": {},
	}, profile)
	back(t, map[string]struct{}{
		"secret-store-locked": {}, "secret-store-denied": {}, "secret-store-unanswered": {},
		"secret-store-unavailable": {}, "audit-unavailable": {}, "secret-needs-rotation": {},
		"secret-missing": {}, "secret-deleted": {}, "secret-refused": {},
	}, func(reason serverv1.LLMProfileStateReason) (any, *serverv1.LLMProfileStateReason) {
		var body serverv1.LLMProfile

		body.State, body.StateReason = "Ready", &reason

		return &serverv1.LLMProfileList{Profiles: []serverv1.LLMProfile{body}}, &reason
	})
}

// A worker's list of workloads has no final state, so the client refuses those two.
func TestWorkloadValues(t *testing.T) {
	t.Parallel()

	for state, listed := range map[workload.State]bool{
		workload.Waiting: true, workload.Provisioning: true, workload.Created: true,
		workload.Running: true, workload.Exited: true, workload.Terminating: true,
		workload.Quarantined: true, workload.Terminated: false, workload.Lost: false,
	} {
		var body serverv1.WorkerRemoval

		body.Workloads.Items = []serverv1.WorkerWorkload{{
			Id: "", Name: nil, State: serverv1.WorkerWorkloadState(serverv1.Value(state)),
		}}

		err := translate(&body)
		got := string(body.Workloads.Items[0].State)

		if listed && (err != nil || got != string(state)) ||
			!listed && !errors.Is(err, serverv1.ErrValue) {
			t.Errorf("%s: got %q, %v", state, got, err)
		}
	}
}

// The stops in the answer to a report have the server's reasons.
func TestStopReason(t *testing.T) {
	t.Parallel()

	stops := []serverv1.WorkerStop{{
		Reason: "UserRequest", Reservation: 1, Start: "", TerminationGrace: "10s", Unknown: false,
	}}
	answer := serverv1.WorkerReportAnswer{Control: nil, Removed: nil, Stops: &stops}

	err := translate(&answer)
	if err != nil || stops[0].Reason != worker.RequestedStop {
		t.Errorf("got %+v, %v", stops, err)
	}
}

func TestSecretAndConditionValues(t *testing.T) {
	t.Parallel()

	back(t, map[secret.State]struct{}{
		secret.Ready: {}, secret.Unchecked: {}, secret.NeedsRotation: {}, secret.Missing: {},
		secret.Deleted: {},
	}, func(state string) (any, *string) {
		var body serverv1.Secret

		body.State = state

		return &body, &body.State
	})
	back(t, map[secret.Expiry]struct{}{
		secret.ExpiryExact: {}, secret.ExpiryEstimated: {}, secret.ExpiryUnknown: {},
		secret.ExpiryNone: {},
	}, func(expiry string) (any, *string) {
		var body serverv1.Secret

		body.Expiry = expiry

		list := &serverv1.SecretList{Secrets: []serverv1.Secret{body}}

		return list, &list.Secrets[0].Expiry
	})

	for _, word := range []string{"true", "false", "unknown"} {
		var body serverv1.Worker

		body.Status.Conditions = []serverv1.WorkerCondition{
			{
				Type:   "Ready",
				Status: serverv1.WorkerConditionStatus(serverv1.Value(word)),
				Reason: nil,
			},
		}

		err := translate(&body)
		if err != nil || string(body.Status.Conditions[0].Status) != word {
			t.Errorf("%s: got %+v, %v", word, body.Status.Conditions, err)
		}
	}
}

// A value that the client doesn't know is an error with the value in it, never an empty
// word.
func TestUnknownValue(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"a new state":   `{"state":"Sleeping"}`,
		"the old state": `{"state":"not-loaded"}`,
		"a new reason":  `{"state":"Ready","stateReason":"TooCold"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, _ := serve(t, func(conn net.Conn) { reply(conn, http.StatusOK, body) })

			_, err := client.ViewLLMProfile(t.Context(), "claude-code:primary")
			quoted := body[strings.LastIndex(body, `:"`)+1 : len(body)-1]
			requireCode(t, err, "server-error: ", quoted)
		})
	}
}
