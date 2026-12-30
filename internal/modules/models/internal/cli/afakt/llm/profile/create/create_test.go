// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/models/internal/cli/afakt/llm/profile/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/models"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	marker         = "made-up-secret-value-not-a-name"
	claudeProvider = "claude-code"
	primaryName    = "primary"
	claudeSecret   = "my-claude"
	testSecretID   = "secret_1"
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

	for _, test := range []struct{ args, want string }{
		{"claude-code primary --secret my-token", "claude-code primary my-token plain"},
		{"anthropic-api work --secret key-1 --json", "anthropic-api work key-1 json"},
		{"openai-api bot --secret secret_abc --plain", "openai-api bot secret_abc plain"},
	} {
		var got string

		opts, root := options()
		status, out := execute(t, opts, root,
			func(_ context.Context, _ create.Servers, request create.Request) error {
				got = strings.Join([]string{
					request.Provider, request.Name, request.Secret, request.Format,
				}, " ")

				return nil
			}, strings.Fields(test.args)...)

		if status != 0 || got != test.want {
			t.Errorf("%s: exit %d, got %q, out %q", test.args, status, got, out)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ args, want string }{
		{"", "accepts 2 arg(s)"},
		{claudeProvider, "accepts 2 arg(s)"},
		{"claude-code primary", "--secret is required"},
		{"claude-code primary --secret=  ", "--secret is required"},
		{"unknown primary --secret s", "unknown LLM provider"},
		{"claude-code BadName --secret s", "invalid LLM profile name"},
		// Neither a refused provider nor a refused name is repeated.
		{marker + "_1 primary --secret s", "unknown LLM provider"},
		{"claude-code " + marker + "_1 --secret s", "invalid LLM profile name"},
		{"claude-code primary --secret s --format yaml", "output format must be"},
	} {
		opts, root := options()
		status, out := execute(t, opts, root,
			func(context.Context, create.Servers, create.Request) error {
				t.Errorf("%s: runner ran", test.args)

				return nil
			}, strings.Fields(test.args)...)

		if status != 1 || !strings.HasPrefix(out, "error: usage: ") ||
			!strings.Contains(out, test.want) || strings.Contains(out, marker) ||
			strings.Contains(out, "BadName") {
			t.Errorf("%s: exit %d, out %q", test.args, status, out)
		}
	}
}

type fakeModels struct {
	profiles []models.LLMProfile
	created  []models.CreateLLMProfileRequest
	loaded   *models.LLMProfile
	loadErr  error
}

func (f *fakeModels) ListLLMProfilesWithResponse(
	context.Context, *models.ListLLMProfilesParams, ...models.RequestEditorFn,
) (*models.ListLLMProfilesResponse, error) {
	resp := new(models.ListLLMProfilesResponse)
	resp.JSON200 = &models.LLMProfileList{Profiles: f.profiles}

	return resp, nil
}

func (f *fakeModels) CreateLLMProfileWithResponse(
	_ context.Context, body models.CreateLLMProfileJSONRequestBody, _ ...models.RequestEditorFn,
) (*models.CreateLLMProfileResponse, error) {
	f.created = append(f.created, body)

	profile := new(models.LLMProfile)
	profile.Id = "llm_profile_1"
	profile.Provider = body.Provider
	profile.Name = body.Name
	profile.Ref = body.Provider + ":" + body.Name
	profile.SecretID = body.SecretID
	profile.State = models.LLMProfileStateNotLoaded

	resp := new(models.CreateLLMProfileResponse)
	resp.JSON201 = profile

	return resp, nil
}

func (f *fakeModels) GetLLMProfileWithResponse(
	context.Context, models.LLMProfileRef, ...models.RequestEditorFn,
) (*models.GetLLMProfileResponse, error) {
	if f.loadErr != nil {
		return nil, f.loadErr
	}

	resp := new(models.GetLLMProfileResponse)
	resp.JSON200 = f.loaded

	return resp, nil
}

type fakeSecrets struct {
	items []secrets.Secret
}

func (f *fakeSecrets) ListSecretsWithResponse(
	context.Context, ...secrets.RequestEditorFn,
) (*secrets.ListSecretsResponse, error) {
	listResp := new(secrets.ListSecretsResponse)
	listResp.JSON200 = &secrets.SecretList{Secrets: f.items}

	return listResp, nil
}

func readyProfile() *models.LLMProfile {
	profile := new(models.LLMProfile)
	profile.Id = "llm_profile_1"
	profile.Provider = claudeProvider
	profile.Name = primaryName
	profile.Ref = claudeProvider + ":" + primaryName
	profile.SecretID = testSecretID
	profile.SecretName = claudeSecret
	profile.Revision = 1
	profile.State = models.LLMProfileStateReady

	return profile
}

func testSecrets() []secrets.Secret {
	var first secrets.Secret

	first.Id = testSecretID
	first.Name = claudeSecret
	first.Type = "claude-code-oauth-token"
	first.State = secrets.SecretStateReady

	var second secrets.Secret

	second.Id = "secret_2"
	second.Name = "my-gh"
	second.Type = "github-token"
	second.State = secrets.SecretStateReady

	return []secrets.Secret{first, second}
}

func TestRunSuccess(t *testing.T) {
	t.Parallel()

	for _, format := range []string{cli.ModePlain, cli.ModeJSON} {
		var out, errOut strings.Builder

		fakeModel := new(fakeModels)
		fakeModel.loaded = readyProfile()
		fakeSec := &fakeSecrets{items: testSecrets()}

		err := create.Run(t.Context(), create.Servers{Models: fakeModel, Secrets: fakeSec},
			create.Request{
				Provider: claudeProvider, Name: primaryName, Secret: claudeSecret,
				Format: format, Out: &out, ErrOut: &errOut,
			})
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}

		if len(fakeModel.created) != 1 || fakeModel.created[0].SecretID != testSecretID {
			t.Fatalf("created: %+v", fakeModel.created)
		}

		checkOutput(t, format, out.String())
	}
}

func checkOutput(t *testing.T, format, got string) {
	t.Helper()

	if format == cli.ModePlain {
		if got != "Profile claude-code:primary is ready.\n" {
			t.Errorf("plain out %q", got)
		}

		return
	}

	var doc map[string]any

	err := json.Unmarshal([]byte(got), &doc)
	if err != nil {
		t.Fatal(err)
	}

	if doc["schema_version"] != "v1" || doc["profile"] == nil {
		t.Errorf("json out %q", got)
	}
}

func TestRunErrors(t *testing.T) {
	t.Parallel()

	fakeSec := &fakeSecrets{items: testSecrets()}

	for _, test := range []struct{ secret, code string }{
		{marker, "secret-not-found"},
		{"my-gh", "secret-type-mismatch"},
	} {
		fakeModel := new(fakeModels)
		fakeModel.loaded = readyProfile()

		err := create.Run(t.Context(), create.Servers{Models: fakeModel, Secrets: fakeSec},
			create.Request{
				Provider: claudeProvider, Name: primaryName, Secret: test.secret,
				Format: cli.ModePlain, Out: &strings.Builder{}, ErrOut: &strings.Builder{},
			})

		code, _ := cli.ErrorCode(err)
		if code != test.code || strings.Contains(err.Error(), marker) ||
			len(fakeModel.created) != 0 {
			t.Errorf("%s: got %v (code %q)", test.code, err, code)
		}
	}

	testExistingAndNotReady(t, fakeSec)
}

func testExistingAndNotReady(t *testing.T, fakeSec *fakeSecrets) {
	t.Helper()

	existing := readyProfile()
	fakeModel := new(fakeModels)
	fakeModel.profiles = []models.LLMProfile{*existing}
	fakeModel.loaded = existing

	err := create.Run(t.Context(), create.Servers{Models: fakeModel, Secrets: fakeSec},
		create.Request{
			Provider: claudeProvider, Name: primaryName, Secret: claudeSecret,
			Format: cli.ModePlain, Out: &strings.Builder{}, ErrOut: &strings.Builder{},
		})
	if code, _ := cli.ErrorCode(err); code != "profile-exists" {
		t.Errorf("existing: %v", err)
	}

	locked := models.LLMProfileStateReasonSecretStoreLocked
	unready := *existing
	unready.State, unready.StateReason = models.LLMProfileStateUnavailable, &locked

	fakeUnready := new(fakeModels)
	fakeUnready.loaded = &unready

	err = create.Run(t.Context(), create.Servers{Models: fakeUnready, Secrets: fakeSec},
		create.Request{
			Provider: claudeProvider, Name: primaryName, Secret: testSecretID,
			Format: cli.ModePlain, Out: &strings.Builder{}, ErrOut: &strings.Builder{},
		})
	if code, _ := cli.ErrorCode(err); code != "secret-store-locked" {
		t.Errorf("not ready: %v", err)
	}

	fakeLoadErr := new(fakeModels)
	fakeLoadErr.loadErr = sdk.ErrUnreachable

	err = create.Run(t.Context(), create.Servers{Models: fakeLoadErr, Secrets: fakeSec},
		create.Request{
			Provider: claudeProvider, Name: primaryName, Secret: testSecretID,
			Format: cli.ModePlain, Out: &strings.Builder{}, ErrOut: &strings.Builder{},
		})
	if code, _ := cli.ErrorCode(err); code != "server-unreachable" ||
		!strings.Contains(err.Error(), "exists now") {
		t.Errorf("loadErr: %v", err)
	}
}
