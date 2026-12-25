// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/llm/profile/create"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
)

const (
	claude      = "claude-code"
	primary     = "primary"
	work        = "claude-code primary --secret work"
	profileID   = "llm_profile_1"
	ready       = "ready"
	unavailable = "unavailable"
	rotate      = "needs-rotation"

	readyLine = "Profile claude-code:primary is ready.\n"
	exists    = "The LLM profile claude-code:primary exists now, but "
	unsure    = exists + "the server didn't say whether it's ready"
	seeLog    = "The server's log can say why"
	hint      = "The server is still loading the secret. If macOS asks for permission, " +
		"choose Always Allow.\n"
)

// fake is a server with a few secrets. Any method that isn't here panics, so a test fails
// if the command asks for a new sign-in.
type fake struct {
	factory.Server //exhaustruct:optional

	taken         []string      //exhaustruct:optional // Names of profiles for Claude.
	empty         bool          //exhaustruct:optional // It has no secrets.
	state, reason string        //exhaustruct:optional // What a view says.
	delay         time.Duration //exhaustruct:optional // Of a view.

	listErr, secretsErr, createErr, viewErr error //exhaustruct:optional

	created []string //exhaustruct:optional // The requests for new profiles.
}

func (f *fake) LLMProfiles(context.Context) ([]factory.LLMProfile, error) {
	profiles := make([]factory.LLMProfile, len(f.taken))
	for i, name := range f.taken {
		profiles[i].Provider, profiles[i].Name, profiles[i].SecretName = claude, name, "saved"
	}

	return profiles, f.listErr
}

func (f *fake) Secrets(context.Context) ([]factory.Secret, error) {
	if f.empty {
		return nil, f.secretsErr
	}

	const token = "claude-code-oauth-token" //nolint:gosec // A type's name.

	secrets := make([]factory.Secret, 4)
	for index, one := range [][4]string{
		{"secret_1", "chat", "codex-login", "ready"},
		{"secret_2", "old", token, rotate},
		{"secret_3", "saved", token, "unchecked"},
		{"secret_4", "work", token, "ready"},
	} {
		secrets[index].Id, secrets[index].Name = one[0], one[1]
		secrets[index].Type, secrets[index].State = one[2], one[3]
	}

	return secrets, f.secretsErr
}

func (f *fake) CreateLLMProfile(
	_ context.Context, provider, name, secretID string,
) (factory.LLMProfile, error) {
	f.created = append(f.created, provider+" "+name+" "+secretID)

	var profile factory.LLMProfile

	profile.Id = profileID

	return profile, f.createErr
}

func (f *fake) ViewLLMProfile(ctx context.Context, ref string) (factory.LLMProfile, error) {
	var profile factory.LLMProfile

	if ref != profileID {
		return profile, errors.Join(cmdutil.NewCodeError("profile-not-found", ref))
	}

	select {
	case <-ctx.Done():
		return profile, errors.Join(context.Cause(ctx))
	case <-time.After(f.delay):
	}

	set(&profile.State, f.state)

	if f.reason != "" {
		allocate(&profile.StateReason)
		set(profile.StateReason, f.reason)
	}

	return profile, f.viewErr
}

// The API's types have no name here, because a command only knows them from the factory.
func set[T ~string](target *T, value string) { *target = T(value) }
func allocate[T any](target **T)             { *target = new(T) }

// execute runs the command, and returns its status and what it wrote.
func execute(ctx context.Context, server *fake, args string) (int, string, string) {
	var (
		stdout, stderr strings.Builder
		deps           factory.Factory
		mode           cmdutil.OutputMode
	)

	deps.Server = server
	cmd := create.NewCmdCreate(deps, create.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(strings.Fields(args))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	status := cmdutil.Exit(cmd.ExecuteContext(ctx), &stderr, mode)

	return status, stdout.String(), stderr.String()
}

func TestCreate(t *testing.T) {
	t.Parallel()

	for _, item := range []string{"work", "secret_4"} {
		server := &fake{state: ready, taken: []string{"other"}}

		status, stdout, stderr := execute(t.Context(), server, "claude-code primary --secret "+item)
		if status != 0 || stdout != readyLine || stderr != "" ||
			!slices.Equal(server.created, []string{"claude-code primary secret_4"}) {
			t.Errorf("%s: %d, %q, %q, created %q", item, status, stdout, stderr, server.created)
		}
	}
}

// None of these may create a profile.
func TestRefusals(t *testing.T) {
	t.Parallel()

	const fitting = "Secrets for claude-code: saved, work\n"

	down := cmdutil.NewCodeError("server-unreachable", "No server.")

	for _, test := range []struct {
		args   string
		server fake
		want   string
	}{
		{"claude-code", fake{}, "usage: accepts 2 arg(s), received 1\n"},
		{
			"claude primary", fake{}, `usage: unknown LLM provider "claude": use one of agy, ` +
				"anthropic-api, claude-code, codex, gemini-api, openai-api\n",
		},
		{
			"claude-code Primary", fake{}, `usage: invalid LLM profile name "Primary": use 1 to 63 ` +
				"lowercase letters, digits, and hyphens, and start with a letter\n",
		},
		{work, fake{listErr: down}, "server-unreachable: No server.\n"},
		{work, fake{secretsErr: down}, "server-unreachable: No server.\n"},
		{
			// The other list isn't asked for.
			work,
			fake{taken: []string{primary, "primary-2"}, secretsErr: down},
			"profile-exists: The LLM profile claude-code:primary exists already, with the secret " +
				"saved. Choose another name: afakt llm profile create claude-code primary-3 " +
				"--secret work\n",
		},
		{
			"claude-code primary", fake{}, "secret-required: An LLM profile needs a saved secret: " +
				"afakt llm profile create claude-code primary --secret SECRET. " + fitting,
		},
		{
			"claude-code primary", fake{empty: true}, "secret-required: An LLM profile needs a " +
				"saved secret: afakt llm profile create claude-code primary --secret SECRET. " +
				"The server has no usable secret for claude-code yet\n",
		},
		{
			"claude-code primary --secret missing",
			fake{},
			"secret-not-found: The server has no secret missing. " + fitting,
		},
		{
			"claude-code primary --secret chat", fake{}, "secret-type-mismatch: The secret chat " +
				"has the type codex-login, and claude-code needs claude-code-oauth-token. " + fitting,
		},
	} {
		status, stdout, stderr := execute(t.Context(), &test.server, test.args)
		if status != 1 || stdout != "" || stderr != "error: "+test.want ||
			len(test.server.created) != 0 {
			t.Errorf("%s: %d, %q, %q, want %q, created %q",
				test.args, status, stdout, stderr, test.want, test.server.created)
		}
	}
}

// Without an answer, nobody knows whether the server saved the profile. The client's text
// says so, and stays.
func TestCreateFails(t *testing.T) {
	t.Parallel()

	server := &fake{createErr: cmdutil.NewCodeError("server-stopped", "It may have saved it.")}

	status, stdout, stderr := execute(t.Context(), server, work)
	if status != 1 || stdout != "" || stderr != "error: server-stopped: It may have saved it.\n" ||
		len(server.created) != 1 {
		t.Errorf("%d, %q, %q, created %q", status, stdout, stderr, server.created)
	}
}

// Once the profile exists, each failure says so, and none counts as success.
func TestNotReady(t *testing.T) {
	t.Parallel()

	const another = "Use another name and a new secret: " +
		"afakt llm profile create claude-code primary-2 --secret NEW-SECRET"

	for _, test := range []struct{ state, reason, want string }{
		{
			unavailable, "secret-store-locked", "Unlock your keychain, or choose Always Allow when " +
				"macOS asks again. The profile then works by itself",
		},
		{
			unavailable, "secret-store-denied", "macOS refused access to its secret. Restart the " +
				"server, use the profile again, and choose Always Allow",
		},
		{
			rotate, "secret-needs-rotation",
			"Its LLM provider no longer accepts the secret. " + another,
		},
		{rotate, "secret-missing", "The value of its secret is gone. " + another},
		{"secret-deleted", "secret-deleted", "The value of its secret is gone. " + another},
		{unavailable, "secret-store-unavailable", seeLog},
		{unavailable, "audit-unavailable", seeLog},
		{"not-loaded", "", seeLog},
	} {
		server := &fake{state: test.state, reason: test.reason}
		want := "error: " + cmp.Or(test.reason, test.state) + ": " + exists + "it isn't ready. " +
			test.want + "\n"

		status, stdout, stderr := execute(t.Context(), server, work)
		if status != 1 || stdout != "" || stderr != want {
			t.Errorf("%s: %d, %q, %q, want %q", test.reason, status, stdout, stderr, want)
		}
	}
}

func TestViewFails(t *testing.T) {
	t.Parallel()

	// The client's text says to run the command again, which would only find the name taken.
	server := &fake{viewErr: cmdutil.NewCodeError("server-stopped", "Run this command again.")}

	status, stdout, stderr := execute(t.Context(), server, work)
	if want := "error: server-stopped: " + unsure + ". Don't create it again. If the server has " +
		"stopped, start it: afakt server start\n"; status != 1 || stdout != "" || stderr != want {
		t.Errorf("%d, %q, %q, want %q", status, stdout, stderr, want)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	status, stdout, stderr = execute(ctx, &fake{delay: time.Hour}, work)
	if want := "error: interrupted: " + unsure + ": context canceled\n"; status != 2 ||
		stdout != "" || stderr != want {
		t.Errorf("%d, %q, %q, want %q", status, stdout, stderr, want)
	}
}

// A person has to learn about the window of macOS while it's open.
func TestSlowView(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		delay time.Duration
		want  string
	}{{time.Second - 1, ""}, {time.Second + 1, hint}, {time.Minute, hint}} {
		synctest.Test(t, func(t *testing.T) {
			server := &fake{state: ready, delay: test.delay}

			status, stdout, stderr := execute(t.Context(), server, work)
			if status != 0 || stdout != readyLine || stderr != test.want {
				t.Errorf("%s: %d, %q, %q, want %q", test.delay, status, stdout, stderr, test.want)
			}
		})
	}
}

// Whatever names are taken, the command in the error works: its name is valid and free.
func TestSuggestedName(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		name := rapid.OneOf( // Rapid draws a long name too rarely by itself.
			rapid.StringMatching(`[a-z][a-z0-9-]{0,62}`),
			rapid.StringMatching(`[a-z][a-z0-9-]{59,62}`),
		).Draw(run, "name")
		taken := append(make([]string, 0, 12), name)

		for len(taken) < cap(taken) {
			_, _, stderr := execute(t.Context(), &fake{taken: taken}, claude+" "+name)
			_, next, _ := strings.Cut(stderr, "afakt llm profile create claude-code ")
			next = strings.TrimSuffix(next, "\n")

			if llmprofile.CheckName(next) != nil || slices.Contains(taken, next) {
				run.Fatalf("with %q: %q", taken, stderr)
			}

			taken = append(taken, next)
		}
	})
}
