// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const (
	useProject = "project_01kc000000e008000000000001"
	useWorker  = "worker_01kc000000e008000000000004"
)

// memoryObjects is an object store in memory.
type memoryObjects map[string][]byte

func (m memoryObjects) Put(_ context.Context, name string, data []byte) (string, error) {
	m[name] = bytes.Clone(data)

	return "1", nil
}

func (m memoryObjects) Get(_ context.Context, name, _ string, _ int64) ([]byte, error) {
	return m[name], nil
}

func (memoryObjects) Remove(context.Context, string, string) error { return nil }

func (memoryObjects) RemoveLeftovers(context.Context, string, time.Time, app.Recorded) error {
	return nil
}

// trialTokens stands in for the secrets module.
type trialTokens struct{}

func (trialTokens) GitHubToken(
	_ context.Context,
	project, name string,
) (workloads.CredentialToken, error) {
	if project != useProject || name != "demo-token" {
		return workloads.CredentialToken{}, workloads.ErrCredentialsUnavailable
	}

	return workloads.NewCredentialToken("fixture token"), nil
}

func createOn(
	t *testing.T,
	reports *app.ReportService,
) (workloads.CreatedWorkload, workloads.Report) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	var report workloads.Report

	report.ID, report.Name, report.Version = useWorker, "studio", "test"
	report.OS, report.Architecture, report.Run, report.Sequence = "linux", "amd64", 1, 1
	report.Complete = true
	report.Allocatable = workloads.WorkerResources{CPUs: 4, MemoryBytes: 16 << 30, Workloads: 1}

	wait, err := reports.Report(ctx, report)
	noError(t, err)

	request := workloads.CreateWorkloadRequest{
		ProjectID: useProject, Name: "demo", RequestKey: "key", TTL: time.Hour,
		Spec: workloads.JobSpec{
			Type: "job", Resources: workloads.JobResources{VCPUs: 2, Memory: "8GiB"},
			Containers: []workloads.JobContainer{{
				Name: "main", Image: "example.test/tools@" + domain.Digest(nil),
				Command: []string{"claude", "--print", "hello"}, StdinContent: nil,
			}},
			LLMProfile: "claude-code:primary",
			Credentials: []workloads.CredentialReference{
				{
					Name: "forge",
					GitHubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
						SecretName: "demo-token",
					},
				},
			},
		},
	}
	created, err := reports.CreateWorkload(ctx, request)
	noError(t, err)
	t.Log("created: workload demo and its first instance")

	if wait() || ctx.Err() != nil {
		t.Fatal("the reservation did not wake the worker's open report")
	}

	answer, err := reports.Answer(ctx, report)
	noError(t, err)

	want := workloads.Offer{InstanceID: created.InstanceID, Reservation: 1, Number: 1}
	if len(answer.Reserved) != 1 || answer.Reserved[0] != want {
		t.Fatalf("got the reservations %+v", answer.Reserved)
	}

	t.Logf("reserved: worker received reservation %d at control %d", want.Reservation, want.Number)

	return created, report
}

func noError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// stopCreated stops the instance with TERM.
func stopCreated(t *testing.T, reports *app.ReportService, created workloads.CreatedWorkload) {
	t.Helper()

	noError(t, reports.StopInstance(t.Context(), useProject, created.WorkloadID,
		created.InstanceID, workloads.Terminate, time.Second))
}

// TestOrdinaryUse makes a workload, claims its instance, reads its output,
// stops it, and confirms its end through the use cases.
func TestOrdinaryUse(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	opened, err := sqlite.Open(ctx, sqlitetest.Path(t), store.Migrations())
	noError(t, err)
	t.Cleanup(func() { _ = opened.Close() })

	server := storetest.NewServer(opened)

	var deps app.Deps

	deps.Store, deps.CredentialTokens = server.Store, trialTokens{}
	reports, claims := app.NewReportService(deps, "test"), app.NewClaims(deps)
	created, report := createOn(t, reports)
	claim := workloads.Claim{
		InstanceID:  created.InstanceID,
		WorkerID:    useWorker,
		Run:         1,
		Reservation: 1,
	}
	claimAndReadCredentials(t, claims, claim, created)

	record, err := server.Record(ctx, useProject, created.WorkloadID)
	noError(t, err)
	t.Logf("claimed: workload %s is %s", record.Name, record.State)

	size := writeAndRead(t, server, created)

	stopCreated(t, reports, created)

	answer, err := reports.Answer(ctx, report)
	noError(t, err)

	want := workloads.Offer{InstanceID: created.InstanceID, Reservation: 1, Number: 1}
	if len(answer.Reserved) != 1 || answer.Reserved[0] != want {
		t.Fatalf("got the reservations %+v", answer.Reserved)
	}

	t.Logf("reserved: worker received reservation %d at control %d", want.Reservation, want.Number)

	return created, report
}

func noError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// TestOrdinaryUse makes a workload, claims its instance, reads its output,
// stops it, and confirms its end through the use cases.
func TestOrdinaryUse(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	opened, err := sqlite.Open(ctx, sqlitetest.Path(t), store.Migrations())
	noError(t, err)
	t.Cleanup(func() { _ = opened.Close() })

	server := storetest.NewServer(opened)

	var deps app.Deps

	deps.Store, deps.CredentialTokens = server.Store, trialTokens{}
	reports, claims := app.NewReportService(deps, "test"), app.NewClaims(deps)
	created, report := createOn(t, reports)
	claim := workloads.Claim{
		InstanceID:  created.InstanceID,
		WorkerID:    useWorker,
		Run:         1,
		Reservation: 1,
	}
	claimAndReadCredentials(t, claims, claim, created)

	record, err := server.Record(ctx, useProject, created.WorkloadID)
	noError(t, err)
	t.Logf("claimed: workload %s is %s", record.Name, record.State)

	size := writeAndRead(t, server, created)

	noError(
		t,
		reports.StopInstance(
			ctx,
			useProject,
			created.WorkloadID,
			created.InstanceID,
			workloads.Terminate,
			time.Second,
		),
	)

	answer, err := reports.Answer(ctx, report)
	noError(t, err)

	if len(answer.Stops) != 1 || answer.Stops[0].Number != 3 || len(answer.Reserved) != 0 {
		t.Fatalf("got the stops %+v and offers %+v", answer.Stops, answer.Reserved)
	}

	t.Logf("stopped: the worker is told %q", answer.Stops[0].Reason)
	noError(t, claims.ConfirmEnd(ctx, workloads.EndReport{
		Claim: claim, CreationMarker: true,
		Result: workloads.Result{
			ExitCode: nil, Reason: workloads.StoppedReason,
			StartedAt: time.Time{}, FinishedAt: time.Time{},
			Stdout: workloads.ResultStream{Size: size, Missing: false},
			Stderr: workloads.ResultStream{Size: 0, Missing: false},
		},
	}))

	ended, err := server.ReadInstance(ctx, useProject, created.WorkloadID, created.InstanceID)
	noError(t, err)
	t.Logf("ended: %s, stdout %s", ended.Outcome, ended.Stdout.State())

	if ended.Outcome != workloads.OutcomeStopped || ended.OutputMissing {
		t.Errorf("got %+v", ended)
	}
}

func claimAndReadCredentials(
	t *testing.T,
	claims app.Claims,
	claim workloads.Claim,
	created workloads.CreatedWorkload,
) {
	t.Helper()

	ctx := t.Context()
	preparation, err := claims.Preparation(ctx, claim)
	noError(t, err)

	if preparation.WorkloadID != created.WorkloadID ||
		preparation.ImageDigest != domain.Digest(nil) {
		t.Fatalf("got preparation %+v", preparation)
	}

	_, err = claims.Credentials(ctx, claim)
	if !errors.Is(err, workloads.ErrClaimRefused) {
		t.Fatalf("a reservation without a claim got %v", err)
	}

	answer, err := claims.Claim(ctx, claim)
	noError(t, err)

	if answer.Receipt.Control != 2 || answer.Receipt.LLMProfile != "claude-code:primary" ||
		!slices.Equal(answer.Receipt.Command, []string{"claude", "--print", "hello"}) {
		t.Fatalf("unexpected claim receipt: %+v", answer.Receipt)
	}

	credentials, err := claims.Credentials(ctx, claim)
	noError(t, err)

	if len(credentials) != 1 || credentials[0].Kind != workloads.GitHubTokenKind ||
		credentials[0].Token.Reveal() != "fixture token" {
		t.Fatal("the claimed instance did not get its credential")
	}
}

// writeAndRead sends the claimed instance's output as its worker does, and reads it
// as the workload's owner does.
func writeAndRead(t *testing.T, server *storetest.Server, created workloads.CreatedWorkload) int64 {
	t.Helper()

	var deps app.Deps

	deps.Store, deps.Content = server.Store, memoryObjects{}
	content := app.NewContentService(deps, useProject, time.Now)
	data := []byte("hello from the workload\n")

	_, err := content.StoreOutput(t.Context(), workloads.OutputPart{
		InstanceID: created.InstanceID, WorkerID: useWorker, Run: 1, Reservation: 1,
		Stream: workloads.Stdout, Offset: 0, Size: 0, Digest: domain.Digest(data),
	}, bytes.NewReader(data))
	noError(t, err)

	read, err := content.ReadOutput(t.Context(), workloads.OutputQuery{
		ProjectID: useProject, WorkloadID: created.WorkloadID, InstanceID: created.InstanceID,
		Stream: workloads.Stdout, Offset: 0, Size: 1024,
	})
	noError(t, err)

	if !bytes.Equal(read.Data, data) {
		t.Errorf("read %q", read.Data)
	}

	t.Logf("output: %q", read.Data)

	return int64(len(data))
}
