// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
	"go.tbhb.dev/afakt/sdk/go/agents"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

// patchCase is what a worker does about the patch of one launch, and what the launch's
// result then says.
type patchCase struct {
	name     string
	patch    *string // The patch that the worker stores, if it does.
	reported *worker.InstanceEndReportPatchFailure
	outcome  agents.AgentLaunchResultOutcome
	reason   string
}

// patchCases are an empty patch, one with content, a reported failure, and a worker
// that stores and reports nothing.
func patchCases() []patchCase {
	succeeded := agents.AgentLaunchResultOutcomeSucceeded
	failed := agents.AgentLaunchResultOutcomeFailed
	tooLarge := worker.InstanceEndReportPatchFailurePatchTooLarge

	return []patchCase{
		{"an empty patch", new(""), nil, succeeded, ""},
		{"a patch with content", new("diff --git a/f b/f\r\n\x00\xff"), nil, succeeded, ""},
		{"a reported failure", nil, &tooLarge, failed, "PatchTooLarge"},
		{"no patch and no report", nil, nil, failed, "PatchMissing"},
	}
}

// The whole program takes what a worker stores and reports about a patch, and each
// launch's result says it, also after a restart of the server.
func TestAgentLaunchPatchWholeProgram(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	site := vmimagetest.PrivateSite(t, testArch)
	server := newTestServer(t)
	server.standIn = standInImage(site)
	server.start(server.workerAPIArgs()...)
	transport := unixClient(server.apiSocket())
	t.Cleanup(transport.CloseIdleConnections)

	createLaunchProfile(t, transport)

	client, err := agents.NewClientWithResponses(testAPI, agents.WithHTTPClient(transport))
	if err != nil {
		t.Fatal(err)

		return
	}

	member := server.newHolder(standInName)
	member.report() // The server checks an image against the processor that a worker reports.

	image := site.Registry.Tagged(vmimagetest.PrivateRepo, "latest").Digest.String()
	results := []agents.AgentLaunchResult{}

	for _, test := range patchCases() {
		launchID := submitPaddedLaunch(t, transport, image)
		runPatchCase(t, member, test)
		results = append(results, checkPatchResult(t, client, launchID, member.id, test))
	}

	server.stop()

	if code := server.exit(); code != 0 {
		t.Fatalf("the server ended with %d", code)
	}

	server.start(server.args...)

	for _, want := range results {
		if got := awaitLaunchResult(t, client, want.LaunchID); !reflect.DeepEqual(got, want) {
			t.Errorf("after a restart: result %+v with patch %+v", got, got.Patch)
		}
	}
}

// checkPatchResult waits for the launch's result, and returns it.
func checkPatchResult(
	t *testing.T, client *agents.ClientWithResponses, launchID, workerID string, test patchCase,
) agents.AgentLaunchResult {
	t.Helper()

	got := awaitLaunchResult(t, client, launchID)
	want := agents.AgentLaunchResult{
		LaunchID: launchID, Worker: workerID, WorkloadID: got.WorkloadID,
		Outcome: test.outcome, Reason: test.reason,
		ExitCode: new(0), Stdout: launchAnswer, Stderr: "", Message: nil, Patch: nil,
	}

	if test.patch != nil {
		sum := sha256.Sum256([]byte(*test.patch))
		want.Patch = &agents.AgentLaunchPatch{
			Size: len(*test.patch), Sha256: hex.EncodeToString(sum[:]),
		}
	}

	if got.WorkloadID == "" || !reflect.DeepEqual(got, want) {
		t.Errorf("%s: result %+v with patch %+v", test.name, got, got.Patch)
	}

	return got
}

// runPatchCase is the worker of the one instance that waits. It sends the answer, stores
// the case's patch, and reports the end.
func runPatchCase(t *testing.T, member *holder, test patchCase) {
	t.Helper()

	instance, claim := claimOffered(t, member)
	size := sendTestOutput(t, member.wire(), instance, claim, launchAnswer)

	if test.patch != nil {
		storePatch(t, member.wire(), instance, claim, *test.patch)
	}

	reportPatchEnd(t, member.wire(), instance, claim, size, test.reported)
}

// claimOffered claims the instance that the server next offers to the worker.
func claimOffered(t *testing.T, member *holder) (string, worker.InstanceClaimRequest) {
	t.Helper()

	var offers []worker.WorkerReservation

	for deadline := time.Now().Add(time.Minute); len(offers) != 1; offers = member.report() {
		if time.Now().After(deadline) {
			t.Fatal("no reservation for the launch")
		}

		time.Sleep(100 * time.Millisecond)
	}

	instance, claim := offers[0].Instance, claimBody(member.run, offers[0].Reservation)

	claimed, err := member.wire().ClaimInstanceWithResponse(t.Context(), instance, claim)
	if err != nil || claimed.JSON200 == nil {
		t.Fatalf("claim: %v", err)
	}

	return instance, claim
}

func storePatch(
	t *testing.T, work *worker.ClientWithResponses, instance string,
	claim worker.InstanceClaimRequest, patch string,
) {
	t.Helper()

	sum := sha256.Sum256([]byte(patch))

	stored, err := work.StoreInstancePatchWithBodyWithResponse(t.Context(), instance,
		&worker.StoreInstancePatchParams{
			Run: claim.Run, Reservation: claim.Reservation,
			Digest: "sha256:" + hex.EncodeToString(sum[:]),
		}, "application/octet-stream", strings.NewReader(patch))
	if err != nil || stored.StatusCode() != http.StatusOK {
		t.Fatalf("store the patch: %v", err)
	}
}

// reportPatchEnd reports the end of an instance, and repeats it as after a lost answer.
func reportPatchEnd(
	t *testing.T, work *worker.ClientWithResponses, instance string,
	claim worker.InstanceClaimRequest, size int, failure *worker.InstanceEndReportPatchFailure,
) {
	t.Helper()

	at := time.Now().UTC().Format(time.RFC3339)
	report := worker.InstanceEndReport{
		Run: claim.Run, Reservation: claim.Reservation, CreationMarker: true,
		Result: worker.InstanceResult{
			ExitCode: new(0), StartedAt: &at, FinishedAt: &at, Reason: nil,
			Stdout: worker.InstanceStreamResult{Size: size, Missing: false},
			Stderr: worker.InstanceStreamResult{Size: 0, Missing: false},
		},
		PatchFailure: new(worker.InstanceEndReportPatchFailure("patch-too-large")),
	}

	// The API doesn't list the module's own spelling of a failure.
	_, err := work.ConfirmInstanceEndWithResponse(t.Context(), instance, report)
	if err == nil || !strings.HasPrefix(err.Error(), "InvalidRequest:") {
		t.Fatalf("an unlisted failure got %v", err)
	}

	report.PatchFailure = failure

	for range 2 {
		ended, err := work.ConfirmInstanceEndWithResponse(t.Context(), instance, report)
		if err != nil || ended.StatusCode() != http.StatusOK {
			t.Fatalf("end: %v", err)
		}
	}
}
