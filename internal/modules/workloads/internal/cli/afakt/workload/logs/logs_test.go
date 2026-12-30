// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package logs_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/logs"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const testWorkloadID = "workload_1"

func options() (logs.Options, *cobra.Command) {
	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	return logs.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: "http://never.invalid", Socket: "", CheckPeer: nil, Timeout: 0,
				MaxAnswer: 0,
			})
		},
		Process: process, Output: cli.RegisterOutputFlags(root),
	}, root
}

func execute(
	t *testing.T, opts logs.Options, root *cobra.Command, run logs.Runner, args ...string,
) (int, string) {
	t.Helper()

	var out strings.Builder

	root.AddCommand(logs.NewCmdLogs(opts, run))
	root.SetArgs(append([]string{"logs"}, args...))
	root.SetOut(&out)
	root.SetErr(&out)

	status := cli.Exit(root.ExecuteContext(t.Context()), &out,
		cli.OutputMode{Format: "", Agent: false})

	return status, out.String()
}

func TestParsingAndErrors(t *testing.T) {
	t.Parallel()

	var got logs.Request

	opts, root := options()
	status, out := execute(t, opts, root,
		func(_ context.Context, _ logs.Server, request logs.Request) error {
			got = request

			return nil
		}, "--follow", testWorkloadID)

	if status != 0 || got.ID != testWorkloadID || !got.Follow {
		t.Errorf("valid: exit %d, got %+v, out %q", status, got, out)
	}

	opts2, root2 := options()
	status, out = execute(t, opts2, root2,
		func(context.Context, logs.Server, logs.Request) error {
			t.Error("runner ran")

			return nil
		})

	if status != 1 || !strings.HasPrefix(out, "error: usage: ") {
		t.Errorf("missing arg: exit %d, out %q", status, out)
	}
}

type chunk struct {
	body  string
	end   int64
	state workloads.WorkloadOutputState
}

type fakeServer struct {
	stdout  []chunk
	stderr  []chunk
	outIdx  int
	errIdx  int
	limited bool
}

func (f *fakeServer) GetWorkloadWithResponse(
	context.Context, workloads.WorkloadID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadResponse, error) {
	found := new(workloads.Workload)
	found.Id = testWorkloadID
	found.FirstStartID = "workload_start_1"

	resp := new(workloads.GetWorkloadResponse)
	resp.JSON200 = found

	return resp, nil
}

func (f *fakeServer) ReadWorkloadOutputWithResponse(
	ctx context.Context, _ workloads.WorkloadID, _ workloads.StartID,
	stream workloads.ReadWorkloadOutputParamsStream, _ *workloads.ReadWorkloadOutputParams,
	_ ...workloads.RequestEditorFn,
) (*workloads.ReadWorkloadOutputResponse, error) {
	deadline, ok := ctx.Deadline()
	if ok && !deadline.IsZero() {
		f.limited = true
	}

	var next chunk

	if stream == workloads.ReadWorkloadOutputParamsStreamStdout {
		next = f.stdout[f.outIdx]
		if f.outIdx+1 < len(f.stdout) {
			f.outIdx++
		}
	} else {
		next = f.stderr[f.errIdx]
		if f.errIdx+1 < len(f.stderr) {
			f.errIdx++
		}
	}

	httpResp := new(http.Response)
	httpResp.StatusCode = http.StatusOK

	resp := new(workloads.ReadWorkloadOutputResponse)
	resp.Body = []byte(next.body)
	resp.HTTPResponse = httpResp
	resp.Headers200 = &workloads.ReadWorkloadOutputResponse200Headers{
		AfaktOutputEnd:   next.end,
		AfaktOutputState: next.state,
		ContentLength:    int64(len(next.body)),
	}

	return resp, nil
}

func TestLogsStored(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	fake := new(fakeServer)
	fake.stdout = []chunk{
		{body: "part1 ", end: 6, state: workloads.WorkloadOutputStateOpen},
		{body: "part2", end: 11, state: workloads.WorkloadOutputStateOpen},
		{body: "", end: 11, state: workloads.WorkloadOutputStateOpen},
	}
	fake.stderr = []chunk{
		{body: "warn\n", end: 5, state: workloads.WorkloadOutputStateOpen},
		{body: "", end: 5, state: workloads.WorkloadOutputStateOpen},
	}

	err := logs.Run(t.Context(), fake, logs.Request{
		ID: testWorkloadID, Follow: false, PollInterval: time.Millisecond,
		Out: &stdout, ErrOut: &stderr,
	})
	if err != nil {
		t.Fatal(err)
	}

	if stdout.String() != "part1 part2" || stderr.String() != "warn\n" {
		t.Errorf("got stdout %q stderr %q", stdout.String(), stderr.String())
	}

	if !fake.limited {
		t.Error("expected ReadWorkloadOutputWithResponse to receive a context deadline")
	}
}

func TestLogsFollow(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	fake := new(fakeServer)
	fake.stdout = []chunk{
		{body: "a", end: 1, state: workloads.WorkloadOutputStateOpen},
		{body: "", end: 1, state: workloads.WorkloadOutputStateOpen},
		{body: "b", end: 2, state: workloads.WorkloadOutputStateComplete},
	}
	fake.stderr = []chunk{
		{body: "", end: 0, state: workloads.WorkloadOutputStateEmpty},
	}

	err := logs.Run(t.Context(), fake, logs.Request{
		ID: testWorkloadID, Follow: true, PollInterval: time.Millisecond,
		Out: &stdout, ErrOut: &stderr,
	})
	if err != nil {
		t.Fatal(err)
	}

	if stdout.String() != "ab" || stderr.String() != "" {
		t.Errorf("got stdout %q stderr %q", stdout.String(), stderr.String())
	}
}

func TestLogsMissing(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	fake := new(fakeServer)
	fake.stdout = []chunk{
		{body: "hi", end: 2, state: workloads.WorkloadOutputStateMissing},
	}
	fake.stderr = []chunk{
		{body: "err", end: 3, state: workloads.WorkloadOutputStateComplete},
	}

	err := logs.Run(t.Context(), fake, logs.Request{
		ID: testWorkloadID, Follow: true, PollInterval: time.Millisecond,
		Out: &stdout, ErrOut: &stderr,
	})

	if code, _ := cli.ErrorCode(err); code != "output-missing" {
		t.Errorf("got err %v (code %q)", err, code)
	}

	if stdout.String() != "hi" || stderr.String() != "err" {
		t.Errorf("expected output to finish before error: %q %q", stdout.String(), stderr.String())
	}
}
