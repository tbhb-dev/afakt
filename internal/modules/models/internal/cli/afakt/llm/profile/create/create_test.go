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

const marker = "made-up-secret-value-not-a-name"

func options() (create.Options, *cobra.Command) {
	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	return create.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: "http://never.invalid", Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
			})
		},
		Process: process, Output: cli.RegisterOutputFlags(root),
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
		{"claude-code", "accepts 2 arg(s)"},
		{"claude-code primary", "--secret is required"},
		{"claude-code primary --secret=  ", "--secret is required"},
		{"unknown primary --secret s", "unknown LLM provider"},
		{"claude-code BadName --secret s", "invalid LLM profile name"},
		{"claude-code primary --secret s --format yaml", "output format must be"},
	} {
		opts, root := options()
		status, out := execute(t, opts, root,
			func(context.Context, create.Servers, create.Request) error {
				t.Errorf("%s: runner ran", test.args)

				return nil
			}, strings.Fields(test.args)...)

		if status != 1 || !strings.HasPrefix(out, "error: usage: ") ||
			!strings.Contains(out, test.want) {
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
	return &models.ListLLMProfilesResponse{
		JSON200: &models.LLMProfileList{Profiles: f.profiles},
	}, nil
}

func (f *fakeModels) CreateLLMProfileWithResponse(
	_ context.Context, body models.CreateLLMProfileJSONRequestBody, _ ...models.RequestEditorFn,
) (*models.CreateLLMProfileResponse, error) {
	f.created = append(f.created, body)

	return &models.CreateLLMProfileResponse{
		JSON201: &models.LLMProfile{
			Id: "llm_profile_1", Provider: body.Provider, Name: body.Name,
			Ref: body.Provider + ":" + body.Name, SecretID: body.SecretID,
			State: models.LLMProfileStateNotLoaded,
		},
	}, nil
}

func (f *fakeModels) GetLLMProfileWithResponse(
	context.Context, models.LLMProfileRef, ...models.RequestEditorFn,
) (*models.GetLLMProfileResponse, error) {
	if f.loadErr != nil {
		return nil, f.loadErr
	}

	return &models.GetLLMProfileResponse{JSON200: f.loaded}, nil
}

type fakeSecrets struct {
	items []secrets.Secret
}

func (f *fakeSecrets) ListSecretsWithResponse(
	context.Context, ...secrets.RequestEditorFn,
) (*secrets.ListSecretsResponse, error) {
	return &secrets.ListSecretsResponse{
		JSON200: &secrets.SecretList{Secrets: f.items},
	}, nil
}

func TestRun(t *testing.T) {
	t.Parallel()

	ready := &models.LLMProfile{
		Id: "llm_profile_1", Provider: "claude-code", Name: "primary",
		Ref: "claude-code:primary", SecretID: "secret_1", SecretName: "my-claude",
		Revision: 1, State: models.LLMProfileStateReady,
	}

	locked := models.LLMProfileStateReasonSecretStoreLocked
	secretList := []secrets.Secret{
		{Id: "secret_1", Name: "my-claude", Type: "claude-code-oauth-token", State: secrets.SecretStateReady},
		{Id: "secret_2", Name: "my-gh", Type: "github-token", State: secrets.SecretStateReady},
	}

	t.Run("success plain and json", func(t *testing.T) {
		t.Parallel()

		for _, format := range []string{cli.ModePlain, cli.ModeJSON} {
			var out, errOut strings.Builder

			fm := &fakeModels{loaded: ready}
			fs := &fakeSecrets{items: secretList}
			err := create.Run(t.Context(), create.Servers{Models: fm, Secrets: fs}, create.Request{
				Provider: "claude-code", Name: "primary", Secret: "my-claude",
				Format: format, Out: &out, ErrOut: &errOut,
			})
			if err != nil {
				t.Fatalf("%s: %v", format, err)
			}

			if len(fm.created) != 1 || fm.created[0].SecretID != "secret_1" {
				t.Fatalf("created: %+v", fm.created)
			}

			if format == cli.ModePlain && out.String() != "Profile claude-code:primary is ready.\n" {
				t.Errorf("plain out %q", out.String())
			}

			if format == cli.ModeJSON {
				var doc map[string]any
				if jsonErr := json.Unmarshal([]byte(out.String()), &doc); jsonErr != nil {
					t.Fatal(jsonErr)
				}

				if doc["schema_version"] != "v1" || doc["profile"] == nil {
					t.Errorf("json out %q", out.String())
				}
			}
		}
	})

	t.Run("refuses missing or wrong secret without echoing input", func(t *testing.T) {
		t.Parallel()

		for _, test := range []struct{ secret, code string }{
			{marker, "secret-not-found"},
			{"my-gh", "secret-type-mismatch"},
		} {
			fm := &fakeModels{loaded: ready}
			fs := &fakeSecrets{items: secretList}
			err := create.Run(t.Context(), create.Servers{Models: fm, Secrets: fs}, create.Request{
				Provider: "claude-code", Name: "primary", Secret: test.secret,
				Format: cli.ModePlain, Out: &strings.Builder{}, ErrOut: &strings.Builder{},
			})

			code, _ := cli.ErrorCode(err)
			if code != test.code || strings.Contains(err.Error(), marker) || len(fm.created) != 0 {
				t.Errorf("%s: got %v (code %q)", test.code, err, code)
			}
		}
	})

	t.Run("existing profile and not ready", func(t *testing.T) {
		t.Parallel()

		fm := &fakeModels{profiles: []models.LLMProfile{*ready}, loaded: ready}
		fs := &fakeSecrets{items: secretList}
		err := create.Run(t.Context(), create.Servers{Models: fm, Secrets: fs}, create.Request{
			Provider: "claude-code", Name: "primary", Secret: "my-claude",
			Format: cli.ModePlain, Out: &strings.Builder{}, ErrOut: &strings.Builder{},
		})

		if code, _ := cli.ErrorCode(err); code != "profile-exists" {
			t.Errorf("existing: %v", err)
		}

		unready := *ready
		unready.State, unready.StateReason = models.LLMProfileStateUnavailable, &locked
		fm2 := &fakeModels{loaded: &unready}
		err = create.Run(t.Context(), create.Servers{Models: fm2, Secrets: fs}, create.Request{
			Provider: "claude-code", Name: "primary", Secret: "secret_1",
			Format: cli.ModePlain, Out: &strings.Builder{}, ErrOut: &strings.Builder{},
		})

		if code, _ := cli.ErrorCode(err); code != "secret-store-locked" {
			t.Errorf("not ready: %v", err)
		}
	})

	t.Run("load failure keeps existing profile message", func(t *testing.T) {
		t.Parallel()

		fm := &fakeModels{loadErr: sdk.ErrUnreachable}
		fs := &fakeSecrets{items: secretList}
		err := create.Run(t.Context(), create.Servers{Models: fm, Secrets: fs}, create.Request{
			Provider: "claude-code", Name: "primary", Secret: "secret_1",
			Format: cli.ModePlain, Out: &strings.Builder{}, ErrOut: &strings.Builder{},
		})

		if code, _ := cli.ErrorCode(err); code != "server-unreachable" ||
			!strings.Contains(err.Error(), "exists now") {
			t.Errorf("loadErr: %v", err)
		}
	})
}
