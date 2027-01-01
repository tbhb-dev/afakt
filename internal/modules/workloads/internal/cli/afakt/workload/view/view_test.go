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
	testInstanceID = "workload_instance_1"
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
	instance *workloads.WorkloadInstance
}

func (f *fakeServer) GetWorkloadWithResponse(
	context.Context, workloads.WorkloadID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadResponse, error) {
	resp := new(workloads.GetWorkloadResponse)
	resp.JSON200 = f.workload

	return resp, nil
}

func (f *fakeServer) GetWorkloadInstanceWithResponse(
	context.Context, workloads.WorkloadID, workloads.InstanceID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadInstanceResponse, error) {
	resp := new(workloads.GetWorkloadInstanceResponse)
	resp.JSON200 = f.instance

	return resp, nil
}

func sampleFake() *fakeServer {
	profile := "claude-code:primary"
	outcome := workloads.WorkloadInstanceOutcomeSucceeded
	exitCode := 0
	creds := []workloads.WorkloadCredential{{
		Name:                      "github",
		GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{SecretName: "work"},
		Placeholder:               nil,
	}}

	container := new(workloads.WorkloadContainer)
	container.Name = "main"
	container.Image = "img@sha256:abc"

	found := new(workloads.Workload)
	found.Id = testWorkloadID
	found.FirstInstanceID = testInstanceID
	found.State = workloads.WorkloadStateExited
	found.Spec = workloads.WorkloadSpec{
		Type:        workloads.WorkloadSpecTypeJob,
		Resources:   workloads.WorkloadResources{Vcpus: 4, Memory: "6GiB"},
		Containers:  []workloads.WorkloadContainer{*container},
		LlmProfile:  &profile,
		Credentials: &creds,
		Workspace:   nil,
	}

	instance := new(workloads.WorkloadInstance)
	instance.Id = testInstanceID
	instance.WorkloadID = testWorkloadID
	instance.State = workloads.WorkloadInstanceStateEnded
	instance.Outcome = &outcome
	instance.ExitCode = &exitCode
	instance.Stdout = workloads.WorkloadOutputStateComplete
	instance.Stderr = workloads.WorkloadOutputStateEmpty

	return &fakeServer{workload: found, instance: instance}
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
		testWorkloadID, "Exited", testInstanceID, "Ended", "Succeeded",
		"0", "4 vCPU, 6GiB", "claude-code:primary", "github=work", "Complete", "Empty",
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

	if doc["schema_version"] != "v1" || doc["workload"] == nil || doc["instance"] == nil {
		t.Errorf("json out: %s", jsonOut.String())
	}
}

// A refusal shows with its worker and the worker's words, which can't control the terminal.
func TestRunShowsRefusal(t *testing.T) {
	t.Parallel()

	fake := sampleFake()
	message := "the server has no usable token\x1b[2J"
	fake.instance.State = workloads.WorkloadInstanceStateWaiting
	fake.instance.Refusal = &workloads.WorkloadInstanceRefusal{
		WorkerName: "alpha", Reason: "ImageTokenMissing", Message: &message, Count: 1,
	}

	var out strings.Builder

	err := view.Run(t.Context(), fake, view.Request{
		ID: testWorkloadID, Format: cli.ModePlain, Out: &out,
	})
	if err != nil {
		t.Fatal(err)
	}

	got := strings.Join(strings.Fields(out.String()), " ")
	if !strings.Contains(got, "Refusal: ImageTokenMissing (worker alpha)") ||
		!strings.Contains(got, "Refusal message: the server has no usable token") ||
		strings.Contains(out.String(), "\x1b") {
		t.Errorf("view: %q", out.String())
	}
}
