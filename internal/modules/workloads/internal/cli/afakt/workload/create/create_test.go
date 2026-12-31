// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/models"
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
		{"--image=", "--image must be an image reference"},
		{"--image " + testImage + " --vcpus 0", "--vcpus"},
		{"--image " + testImage + " --vcpus 1025", "--vcpus"},
		{"--image " + testImage + " --memory 6GBx", "--memory"},
		{"--image " + testImage + " --llm-profile Bad", "--llm-profile"},
		{"--llm-profile codex:", "--llm-profile"},
		{"--allow-private 8.8.8.8:53", "private IPv4 address"},
		{"--allow-private 10.0.0.5", "private IPv4 address"},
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
	got      []workloads.WorkloadSpec
	err      error
	noAnswer bool

	// What the server says about an LLM profile. Without a state, it's ready.
	asked   []string
	profile models.LLMProfile
	absent  error
}

func (f *fakeServer) GetLLMProfileWithResponse(
	_ context.Context, ref models.LLMProfileRef, _ ...models.RequestEditorFn,
) (*models.GetLLMProfileResponse, error) {
	f.asked = append(f.asked, ref)

	if f.absent != nil {
		return nil, f.absent
	}

	profile := f.profile
	if profile.State == "" {
		profile.State = models.LLMProfileStateReady
	}

	response := new(models.GetLLMProfileResponse)
	response.JSON200 = &profile

	return response, nil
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
			LLMProfile: testProfile, GitHubToken: testSecretName, AllowPrivate: nil,
			Command: []string{"/bin/agent", "--flag"}, Format: format, Out: &out,
		})
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}

		checkSpec(t, server.got)
		checkOutput(t, format, out.String())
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
		len(
			spec.Containers,
		) != 1 || spec.Containers[0].Image == nil || *spec.Containers[0].Image != testImage ||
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

const (
	workRef     = "claude-code:work"
	notReadyErr = "profile-not-ready"
)

// named asks for a small workload with the LLM profile name.
func named(name string) create.Request {
	return create.Request{
		Image: "", VCPUs: 1, Memory: "1GiB", LLMProfile: name, GitHubToken: "",
		AllowPrivate: nil, Command: nil, Format: "", Out: nil, StdinContent: nil,
	}
}

// A bare name is a Claude Code profile, and without --image and --allow-private
// the spec leaves both to the server.
func TestShortOptions(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ given, want string }{
		{"work", workRef},
		{workRef, workRef},
		{"codex:work", "codex:work"},
		{"agy:work", "agy:work"},
	} {
		server := new(fakeServer)

		_, err := create.Create(t.Context(), server, named(test.given))
		if err != nil {
			t.Fatalf("%s: %v", test.given, err)
		}

		spec := server.got[0]
		if !slices.Equal(server.asked, []string{test.want}) || spec.LlmProfile == nil ||
			*spec.LlmProfile != test.want || spec.Containers[0].Image != nil ||
			spec.AllowPrivate != nil {
			t.Errorf("%s: asked %v, sent %+v", test.given, server.asked, spec)
		}
	}
}

// The flags reach the request: an image as written, and each private target.
func TestImageAndTargets(t *testing.T) {
	t.Parallel()

	var got create.Request

	opts, root := options()
	status, out := execute(t, opts, root,
		func(_ context.Context, _ create.Server, request create.Request) error {
			got = request

			return nil
		},
		"--image", "debian:stable",
		"--allow-private", "10.0.0.5:5432", "--allow-private", "192.168.1.2:80",
	)

	server := new(fakeServer)
	got.LLMProfile = ""
	_, err := create.Create(t.Context(), server, got)

	want := []string{"10.0.0.5:5432", "192.168.1.2:80"}
	if status != 0 || err != nil || *server.got[0].Containers[0].Image != "debian:stable" ||
		server.got[0].AllowPrivate == nil || !slices.Equal(*server.got[0].AllowPrivate, want) {
		t.Errorf("exit %d, %q, sent %+v, %v", status, out, server.got, err)
	}
}

// Safety: with a profile that the server lacks or can't use, no workload is
// created, and the message says what to run.
func TestProfileNotUsable(t *testing.T) {
	t.Parallel()

	refused := new(sdk.Error)
	refused.Status, refused.Problem.Code = 404, "ProfileNotFound"

	rotate := models.LLMProfileStateReasonSecretNeedsRotation
	locked := models.LLMProfileStateReasonSecretStoreLocked

	var profile models.LLMProfile

	for name, test := range map[string]struct {
		absent error
		state  models.LLMProfileState
		reason *models.LLMProfileStateReason
		code   string
		want   string
	}{
		"missing": {
			refused, "", nil, "profile-not-found",
			"afakt-next secret create claude-code-oauth-token work, then " +
				"afakt-next llm profile create claude-code work --secret work",
		},
		"old secret": {
			nil, models.LLMProfileStateNeedsRotation, &rotate, notReadyErr,
			"afakt-next llm profile create claude-code work-2 --secret work-2",
		},
		"locked": {
			nil, models.LLMProfileStateUnavailable, &locked, notReadyErr,
			"keychain",
		},
		"unavailable": {
			nil, models.LLMProfileStateUnavailable, nil, notReadyErr,
			"Unavailable. The server's log can say why.",
		},
	} {
		server := new(fakeServer)
		server.absent, server.profile = test.absent, profile
		server.profile.State, server.profile.StateReason = test.state, test.reason

		_, err := create.Create(t.Context(), server, named("work"))

		code, _ := cli.ErrorCode(err)
		if code != test.code || !strings.Contains(err.Error(), test.want) || len(server.got) != 0 {
			t.Errorf("%s: %q, %v, sent %d", name, code, err, len(server.got))
		}
	}
}
