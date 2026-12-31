// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package view_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/view"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	testWorkloadID = "workload_1"
	testStartID    = "workload_start_1"
)

func options() (view.Options, *cobra.Command) {
	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	return view.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: "http://never.invalid", Socket: "", CheckPeer: nil, Timeout: 0,
				MaxAnswer: 0,
			})
		},
		Process: process, Output: cli.RegisterOutputFlags(root, "AFAKT_NEXT_"),
	}, root
}

func execute(
	t *testing.T, opts view.Options, root *cobra.Command, run view.Runner, args ...string,
) (int, string) {
	t.Helper()

	var out strings.Builder

	root.AddCommand(view.NewCmdView(opts, run))
	root.SetArgs(append([]string{"view"}, args...))
	root.SetOut(&out)
	root.SetErr(&out)

	status := cli.Exit(root.ExecuteContext(t.Context()), &out,
		cli.OutputMode{Format: "", Agent: false})

	return status, out.String()
}

func TestParsingAndErrors(t *testing.T) {
	t.Parallel()

	var got view.Request

	opts, root := options()
	status, out := execute(t, opts, root,
		func(_ context.Context, _ view.Server, request view.Request) error {
			got = request

			return nil
		}, testWorkloadID, "--json")

	if status != 0 || got.ID != testWorkloadID || got.Format != cli.ModeJSON {
		t.Errorf("valid: exit %d, got %+v, out %q", status, got, out)
	}

	opts2, root2 := options()
	status, out = execute(t, opts2, root2,
		func(context.Context, view.Server, view.Request) error {
			t.Error("runner ran")

			return nil
		})

	if status != 1 || !strings.HasPrefix(out, "error: usage: ") {
		t.Errorf("missing arg: exit %d, out %q", status, out)
	}
}

type fakeServer struct {
	workload *workloads.Workload
	start    *workloads.WorkloadStart
}

func (f *fakeServer) GetWorkloadWithResponse(
	context.Context, workloads.WorkloadID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadResponse, error) {
	resp := new(workloads.GetWorkloadResponse)
	resp.JSON200 = f.workload

	return resp, nil
}

func (f *fakeServer) GetWorkloadStartWithResponse(
	context.Context, workloads.WorkloadID, workloads.StartID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadStartResponse, error) {
	resp := new(workloads.GetWorkloadStartResponse)
	resp.JSON200 = f.start

	return resp, nil
}

func sampleFake() *fakeServer {
	profile := "claude-code:primary"
	outcome := workloads.WorkloadStartOutcomeSucceeded
	exitCode := 0
	creds := []workloads.WorkloadCredential{{
		Name:                      "github",
		GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{SecretName: "work"},
	}}

	container := new(workloads.WorkloadContainer)
	container.Name = "main"
	container.Image = "img@sha256:abc"

	found := new(workloads.Workload)
	found.Id = testWorkloadID
	found.FirstStartID = testStartID
	found.State = workloads.WorkloadStateExited
	found.Spec = workloads.WorkloadSpec{
		Type: workloads.WorkloadSpecTypeJob,
		Resources: workloads.WorkloadResources{
			Vcpus: 4, Memory: "6GiB",
			Disks: &workloads.WorkloadDisks{Workspace: new("64GiB"), Scratch: new("32GiB")},
		},
		Containers:  []workloads.WorkloadContainer{*container},
		LlmProfile:  &profile,
		Credentials: &creds,
	}

	start := new(workloads.WorkloadStart)
	start.Id = testStartID
	start.WorkloadID = testWorkloadID
	start.State = workloads.WorkloadStartStateEnded
	start.Outcome = &outcome
	start.ExitCode = &exitCode
	start.Stdout = workloads.WorkloadOutputStateComplete
	start.Stderr = workloads.WorkloadOutputStateEmpty

	return &fakeServer{workload: found, start: start}
}

func TestRunPlain(t *testing.T) {
	t.Parallel()

	var plainOut strings.Builder

	err := view.Run(t.Context(), sampleFake(), view.Request{
		ID: testWorkloadID, Format: cli.ModePlain, Out: &plainOut,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		testWorkloadID, "Exited", testStartID, "Ended", "Succeeded",
		"0", "4 vCPU, 6GiB", "workspace 64GiB, scratch 32GiB", "claude-code:primary", "github=work", "Complete", "Empty",
	} {
		if !strings.Contains(plainOut.String(), want) {
			t.Errorf("plain output missing %q: %s", want, plainOut.String())
		}
	}
}

func TestRunJSON(t *testing.T) {
	t.Parallel()

	var jsonOut strings.Builder

	err := view.Run(t.Context(), sampleFake(), view.Request{
		ID: testWorkloadID, Format: cli.ModeJSON, Out: &jsonOut,
	})
	if err != nil {
		t.Fatal(err)
	}

	var doc map[string]any

	err = json.Unmarshal([]byte(jsonOut.String()), &doc)
	if err != nil {
		t.Fatal(err)
	}

	if doc["schema_version"] != "v1" || doc["workload"] == nil || doc["start"] == nil {
		t.Errorf("json out: %s", jsonOut.String())
	}
}
