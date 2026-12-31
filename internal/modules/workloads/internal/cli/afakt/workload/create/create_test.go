// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	testImage = "example.test/agent@sha256:" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testProfile    = "claude-code:primary"
	testSecretName = "work"
	marker         = "ghp_NOT_A_NAME_SECRET_VALUE"
)

func options() (create.Options, *cobra.Command) {
	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	return create.Options{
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
	t *testing.T, opts create.Options, root *cobra.Command, run create.Runner, args ...string,
) (int, string) {
	t.Helper()

	var out strings.Builder

	root.AddCommand(create.NewCmdCreate(opts, run))
	root.SetArgs(append([]string{"create"}, args...))
	root.SetOut(&out)
	root.SetErr(&out)

	status := cli.Exit(root.ExecuteContext(t.Context()), &out,
		cli.OutputMode{Format: "", Agent: false})

	return status, out.String()
}

func TestParsing(t *testing.T) {
	t.Parallel()

	var got create.Request

	opts, root := options()
	status, out := execute(t, opts, root,
		func(_ context.Context, _ create.Server, request create.Request) error {
			got = request

			return nil
		},
		"--image", testImage,
		"--llm-profile", testProfile,
		"--github-token", testSecretName,
		"--json",
		"--", "sh", "-c", "echo hi",
	)

	if status != 0 {
		t.Fatalf("exit %d, out %q", status, out)
	}

	if got.Image != testImage || got.VCPUs != 4 || got.Memory != "6GiB" ||
		got.LLMProfile != testProfile || got.GitHubToken != testSecretName ||
		got.Format != cli.ModeJSON || !slices.Equal(got.Command, []string{"sh", "-c", "echo hi"}) {
		t.Errorf("unexpected request: %+v", got)
	}
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ args, want string }{
		{"", "--image is required"},
		{"--image example.test/agent:latest", "digest"},
		{"--image " + testImage + " --vcpus 0", "--vcpus"},
		{"--image " + testImage + " --vcpus 1025", "--vcpus"},
		{"--image " + testImage + " --memory 6GBx", "--memory"},
		{"--image " + testImage + " --llm-profile bad", "--llm-profile"},
		{"--image " + testImage + " --github-token " + marker, "--github-token"},
		{"--image " + testImage + " echo hi", "put -- before the command"},
	} {
		opts, root := options()
		status, out := execute(t, opts, root,
			func(context.Context, create.Server, create.Request) error {
				t.Errorf("%s: runner ran", test.args)

				return nil
			}, strings.Fields(test.args)...)

		if status != 1 || !strings.HasPrefix(out, "error: usage: ") ||
			!strings.Contains(out, test.want) || strings.Contains(out, marker) {
			t.Errorf("%s: exit %d, out %q", test.args, status, out)
		}
	}
}

type fakeServer struct {
	weaker   *workloads.IsolationLevel
	got      []workloads.WorkloadSpec
	err      error
	noAnswer bool
}

func (f *fakeServer) CreateWorkloadWithResponse(
	_ context.Context, body workloads.CreateWorkloadJSONRequestBody, _ ...workloads.RequestEditorFn,
) (*workloads.CreateWorkloadResponse, error) {
	f.got = append(f.got, body)

	resp := new(workloads.CreateWorkloadResponse)
	if !f.noAnswer {
		created := new(workloads.Workload)
		created.Id = "workload_0123456789abcdefghjkmnpqrs"
		created.FirstInstanceID = "workload_instance_0123456789abcdefghjkmnpqrs"
		created.Spec = body
		created.State = workloads.WorkloadStateWaiting
		created.WeakerIsolationLevel = f.weaker
		resp.JSON201 = created
	}

	return resp, f.err
}

func TestRun(t *testing.T) {
	t.Parallel()

	for _, format := range []string{cli.ModePlain, cli.ModeJSON} {
		var out strings.Builder

		server := new(fakeServer)

		err := create.Run(t.Context(), server, create.Request{
			Image: testImage, VCPUs: 2, Memory: "4GiB", StdinContent: nil,
			LLMProfile: testProfile, GitHubToken: testSecretName,
			Command: []string{"/bin/agent", "--flag"}, Format: format, Out: &out,
			ErrOut: io.Discard,
		})
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}

		checkSpec(t, server.got)
		checkOutput(t, format, out.String())
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// The warning goes to standard error, so that the output stays the ID or one document.
// The workload exists by then, so a warning that fails still leaves its ID.
func TestRunWeakerIsolation(t *testing.T) {
	t.Parallel()

	const printed = "workload_0123456789abcdefghjkmnpqrs\n"

	var out, errOut strings.Builder

	server := new(fakeServer)
	server.weaker = new(workloads.IsolationLevelHyperVGroup)

	var request create.Request

	request.Image, request.Format = testImage, cli.ModePlain
	request.Out, request.ErrOut = &out, &errOut

	err := create.Run(t.Context(), server, request)
	if err != nil || out.String() != printed ||
		!strings.HasPrefix(errOut.String(), "warning: weaker isolation (Hyper-V group): ") ||
		!strings.Contains(errOut.String(), "every virtual machine") ||
		!strings.Contains(errOut.String(), "any file on the computer") {
		t.Errorf("%v, out %q, err %q", err, out.String(), errOut.String())
	}

	out.Reset()

	request.ErrOut = brokenWriter{}

	err = create.Run(t.Context(), server, request)
	if !errors.Is(err, io.ErrClosedPipe) || out.String() != printed {
		t.Errorf("broken stderr: %v, out %q", err, out.String())
	}
}

func checkSpec(t *testing.T, got []workloads.WorkloadSpec) {
	t.Helper()

	if len(got) != 1 {
		t.Fatalf("got %d requests", len(got))
	}

	spec := got[0]
	checkSpecContainer(t, spec)
	checkSpecAuth(t, spec)
}

func checkSpecContainer(t *testing.T, spec workloads.WorkloadSpec) {
	t.Helper()

	if spec.Type != workloads.WorkloadSpecTypeJob ||
		spec.Resources.Vcpus != 2 || spec.Resources.Memory != "4GiB" ||
		len(spec.Containers) != 1 || spec.Containers[0].Image != testImage ||
		!slices.Equal(spec.Containers[0].Command, []string{"/bin/agent", "--flag"}) {
		t.Errorf("unexpected container spec: %+v", spec)
	}
}

func checkSpecAuth(t *testing.T, spec workloads.WorkloadSpec) {
	t.Helper()

	if spec.LlmProfile == nil || *spec.LlmProfile != testProfile ||
		spec.Credentials == nil || len(*spec.Credentials) != 1 ||
		(*spec.Credentials)[0].GithubPersonalAccessToken.SecretName != testSecretName {
		t.Errorf("unexpected auth spec: %+v", spec)

		return
	}

	placeholder := (*spec.Credentials)[0].Placeholder
	if placeholder == nil || !placeholder.Generate ||
		!slices.Equal(placeholder.EnvNames, []string{"GH_TOKEN"}) {
		t.Errorf("gh gets no placeholder: %+v", placeholder)
	}
}

func checkOutput(t *testing.T, format, got string) {
	t.Helper()

	if format == cli.ModePlain {
		if got != "workload_0123456789abcdefghjkmnpqrs\n" {
			t.Errorf("plain out %q", got)
		}

		return
	}

	var doc map[string]any

	err := json.Unmarshal([]byte(got), &doc)
	if err != nil {
		t.Fatal(err)
	}

	if doc["schema_version"] != "v1" || doc["workload"] == nil {
		t.Errorf("json out %q", got)
	}
}
