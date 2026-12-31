// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package stop_test

import (
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/stop"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const testWorkloadID = "workload_1"

func options() (stop.Options, *cobra.Command) {
	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	return stop.Options{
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
	t *testing.T, opts stop.Options, root *cobra.Command, run stop.Runner, args ...string,
) (int, string) {
	t.Helper()

	var out strings.Builder

	root.AddCommand(stop.NewCmdStop(opts, run))
	root.SetArgs(append([]string{"stop"}, args...))
	root.SetOut(&out)
	root.SetErr(&out)

	status := cli.Exit(root.ExecuteContext(t.Context()), &out,
		cli.OutputMode{Format: "", Agent: false})

	return status, out.String()
}

func TestParsingAndErrors(t *testing.T) {
	t.Parallel()

	var got stop.Request

	opts, root := options()
	status, out := execute(t, opts, root,
		func(_ context.Context, _ stop.Server, request stop.Request) error {
			got = request

			return nil
		}, testWorkloadID)

	if status != 0 || got.ID != testWorkloadID {
		t.Errorf("valid: exit %d, got %+v, out %q", status, got, out)
	}

	opts2, root2 := options()
	status, out = execute(t, opts2, root2,
		func(context.Context, stop.Server, stop.Request) error {
			t.Error("runner ran")

			return nil
		})

	if status != 1 || !strings.HasPrefix(out, "error: usage: ") {
		t.Errorf("missing arg: exit %d, out %q", status, out)
	}
}

type fakeServer struct {
	stoppedID       string
	stoppedInstance string
}

func (f *fakeServer) GetWorkloadWithResponse(
	context.Context, workloads.WorkloadID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadResponse, error) {
	found := new(workloads.Workload)
	found.Id = testWorkloadID
	found.FirstInstanceID = "workload_instance_1"

	resp := new(workloads.GetWorkloadResponse)
	resp.JSON200 = found

	return resp, nil
}

func (f *fakeServer) StopWorkloadInstanceWithResponse(
	_ context.Context, workloadID workloads.WorkloadID, instance workloads.InstanceID,
	_ workloads.StopWorkloadInstanceJSONRequestBody, _ ...workloads.RequestEditorFn,
) (*workloads.StopWorkloadInstanceResponse, error) {
	f.stoppedID, f.stoppedInstance = workloadID, instance

	stopped := new(workloads.WorkloadInstance)
	stopped.Id = instance
	stopped.WorkloadID = workloadID
	stopped.Status.Phase = workloads.WorkloadInstanceStatusPhaseStopping

	resp := new(workloads.StopWorkloadInstanceResponse)
	resp.JSON200 = stopped

	return resp, nil
}

func TestRun(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	fake := new(fakeServer)

	err := stop.Run(t.Context(), fake, stop.Request{ID: testWorkloadID, Out: &out})
	if err != nil {
		t.Fatal(err)
	}

	if fake.stoppedID != testWorkloadID || fake.stoppedInstance != "workload_instance_1" ||
		out.String() != "workload_1 (Stopping)\n" {
		t.Errorf("got id %q instance %q out %q", fake.stoppedID, fake.stoppedInstance, out.String())
	}
}
