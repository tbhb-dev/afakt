// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package delete_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	deletecmd "go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/delete"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const testID = "workload_1"

var errDown = errors.New("connection refused")

// fakeServer answers each look with the next of looks, and then the last one again.
type fakeServer struct {
	//exhaustruct:optional
	terminateErr error
	//exhaustruct:optional
	terminateEmpty bool
	//exhaustruct:optional
	looks []*workloads.Workload // Nil stands for a failed look.
	//exhaustruct:optional
	looked int
	//exhaustruct:optional
	terminated []string
}

func workloadIn(
	state workloads.WorkloadState,
	left *workloads.WorkloadFilesLeft,
) *workloads.Workload {
	found := new(workloads.Workload)
	found.Id, found.State, found.FilesLeft = testID, state, left

	return found
}

// unconfirmed is a workload whose worker was removed before it confirmed.
func unconfirmed() *workloads.Workload {
	found := workloadIn(workloads.WorkloadStateTerminated, nil)
	found.UnconfirmedWorkerID = new("worker_1")

	return found
}

func (f *fakeServer) TerminateWorkloadWithResponse(
	_ context.Context, id workloads.WorkloadID, _ ...workloads.RequestEditorFn,
) (*workloads.TerminateWorkloadResponse, error) {
	f.terminated = append(f.terminated, id)

	if f.terminateErr != nil {
		return nil, f.terminateErr
	}

	response := new(workloads.TerminateWorkloadResponse)
	if !f.terminateEmpty {
		response.JSON200 = workloadIn(workloads.WorkloadStateTerminating, nil)
	}

	return response, nil
}

func (f *fakeServer) GetWorkloadWithResponse(
	context.Context, workloads.WorkloadID, ...workloads.RequestEditorFn,
) (*workloads.GetWorkloadResponse, error) {
	look := f.looks[min(f.looked, len(f.looks)-1)]
	f.looked++

	if look == nil {
		return nil, errDown
	}

	response := new(workloads.GetWorkloadResponse)
	response.JSON200 = look

	return response, nil
}

// waitCase is what one deletion looks like to the command.
type waitCase struct {
	name string
	fake fakeServer
	//exhaustruct:optional
	out string
	//exhaustruct:optional
	want string
	//exhaustruct:optional
	hint string
}

func waitCases() []waitCase {
	going := workloadIn(workloads.WorkloadStateTerminating, nil)
	gone := workloadIn(workloads.WorkloadStateTerminated, nil)
	left := workloadIn(workloads.WorkloadStateTerminating,
		&workloads.WorkloadFilesLeft{Path: "/w/.deleted-1", Reason: "permission denied"})

	return []waitCase{
		{
			name: "deleted after a look that failed",
			fake: fakeServer{looks: []*workloads.Workload{going, nil, gone}},
			out:  testID + " (Terminated)\n",
		},
		{
			name: "files left", fake: fakeServer{looks: []*workloads.Workload{left}},
			want: `delete workload "workload_1": workload stopped, but not all its files were ` +
				"deleted: /w/.deleted-1 is still there: permission denied: fix that, and run " +
				"'afakt-next workload delete workload_1'",
		},
		{
			name: "worker removed", fake: fakeServer{looks: []*workloads.Workload{unconfirmed()}},
			want: `delete workload "workload_1": worker worker_1 was removed before it said ` +
				"that the files are gone, so they may still be on its computer",
		},
		{
			name: "still going", fake: fakeServer{looks: []*workloads.Workload{going}},
			want: `workload "workload_1" isn't deleted yet: the removal goes on until the ` +
				"server has the output",
			hint: "afakt-next workload view workload_1",
		},
		{name: "no server", fake: fakeServer{terminateErr: errDown}, want: errDown.Error()},
		{name: "no answer", fake: fakeServer{terminateEmpty: true}, want: "answer"},
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	for _, test := range waitCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			fake := test.fake

			err := deletecmd.Run(t.Context(), &fake, deletecmd.Request{
				ID: testID, Out: &out, Limit: time.Second,
			})

			message := ""
			if err != nil {
				message = err.Error()
			}

			if out.String() != test.out || (test.want == "") != (err == nil) ||
				!strings.Contains(message, test.want) || cli.Hint(err) != test.hint {
				t.Errorf("out %q, err %q, hint %q", out.String(), message, cli.Hint(err))
			}

			if len(fake.terminated) != 1 || fake.terminated[0] != testID {
				t.Errorf("asked to delete %v", fake.terminated)
			}
		})
	}
}

// An interrupt ends the wait as itself, and doesn't read as a slow removal.
func TestAwaitInterrupted(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	fake := &fakeServer{looks: []*workloads.Workload{
		workloadIn(workloads.WorkloadStateTerminating, nil),
	}}

	err := deletecmd.Await(ctx, fake, testID, 0)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v", err)
	}
}

func execute(t *testing.T, address string, args ...string) (int, string) {
	t.Helper()

	var out strings.Builder

	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	root.AddCommand(deletecmd.NewCmdDelete(deletecmd.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: address, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
			})
		},
		Process: process, Output: cli.RegisterOutputFlags(root, "AFAKT_NEXT_"),
	}, deletecmd.Run))
	root.SetArgs(append([]string{"delete"}, args...))
	root.SetOut(&out)
	root.SetErr(&out)

	status := cli.Exit(root.ExecuteContext(t.Context()), &out,
		cli.OutputMode{Format: "", Agent: false})

	return status, out.String()
}

func TestCommand(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"workload_1","state":"Terminated"}`))
	}))
	t.Cleanup(server.Close)

	status, out := execute(t, server.URL, testID)
	if status != 0 || out != testID+" (Terminated)\n" {
		t.Errorf("deleted: exit %d, out %q", status, out)
	}

	status, out = execute(t, server.URL)
	if status != 1 || !strings.HasPrefix(out, "error: usage: ") {
		t.Errorf("no ID: exit %d, out %q", status, out)
	}

	status, out = execute(t, "http://127.0.0.1:1", testID)
	if status != 1 || !strings.HasPrefix(out, "error: ") {
		t.Errorf("no server: exit %d, out %q", status, out)
	}
}
