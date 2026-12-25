// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/llm/profile/create"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	noSecret = "claude-code primary"
	work     = noSecret + " --secret work"
	saved    = noSecret + " secret_4" // What the server gets from work.
	ready    = `{"state":"ready"}`
	exists   = "The LLM profile claude-code:primary exists now, but "
	unsure   = "LLM profile claude-code:primary exists now, but the server didn't say whether it's ready"
	hint     = "The server is still loading the secret. If macOS asks for permission, " +
		"choose Always Allow.\n"
	//nolint:gosec // The word "token" is in a type's name.
	secrets = `[{"id":"secret_1","name":"chat","type":"codex-login","state":"ready"},
		{"id":"secret_2","name":"old","type":"claude-code-oauth-token","state":"needs-rotation"},
		{"id":"secret_3","name":"new","type":"claude-code-oauth-token","state":"unchecked"},
		{"id":"secret_4","name":"work","type":"claude-code-oauth-token","state":"ready"}]`
)

// fake is a server that answers with JSON. Any method that isn't here panics, so a test
// fails if the command asks for a new sign-in.
type fake struct {
	factory.Server //exhaustruct:optional

	profiles, view string        //exhaustruct:optional
	delay          time.Duration //exhaustruct:optional // Of the view.
	failing        string        //exhaustruct:optional // The method that gives err.
	err            error         //exhaustruct:optional
	created        []string      //exhaustruct:optional // The requests for a profile.
}

//nolint:ireturn // It returns records.
func answer[T any](server *fake, method, text string) (T, error) {
	var value T
	if server.failing == method {
		return value, errors.Join(server.err)
	}

	return value, errors.Join(json.Unmarshal([]byte(text), &value))
}

func (f *fake) LLMProfiles(context.Context) ([]factory.LLMProfile, error) {
	return answer[[]factory.LLMProfile](f, "profiles", cmp.Or(f.profiles, "[]"))
}

func (f *fake) Secrets(context.Context) ([]factory.Secret, error) {
	return answer[[]factory.Secret](f, "secrets", secrets)
}

func (f *fake) CreateLLMProfile(
	_ context.Context, provider, name, secretID string,
) (factory.LLMProfile, error) {
	f.created = append(f.created, provider+" "+name+" "+secretID)

	return answer[factory.LLMProfile](f, "create", `{"id":"llm_profile_1"}`)
}

func (f *fake) ViewLLMProfile(_ context.Context, ref string) (factory.LLMProfile, error) {
	<-time.After(f.delay)

	return answer[factory.LLMProfile](f, "view of "+ref, f.view)
}

// check runs the command. It wants success if status is 0, and otherwise standard error to
// start with want. created is what the server gets.
func check(t *testing.T, server *fake, args string, status int, want string, created ...string) {
	t.Helper()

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

	got := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &stderr, mode)
	out, diagnostic := stdout.String(), stderr.String()

	if got != status || !strings.HasPrefix(diagnostic, want) || (got == 0 && diagnostic != want) ||
		(got == 0) != (out == "Profile claude-code:primary is ready.\n") ||
		!slices.Equal(server.created, created) {
		t.Errorf("%s: %d, %q, %q, want %q, created %q",
			args, got, out, diagnostic, want, server.created)
	}
}

// Nothing here asks for a sign-in, also for the second profile with a secret.
func TestCreate(t *testing.T) {
	t.Parallel()

	others := `[{"provider":"claude-code","name":"other"},{"provider":"codex","name":"primary"}]`
	check(t, &fake{profiles: others, view: ready}, work, 0, "", saved)
	check(t, &fake{view: ready}, noSecret+" --secret secret_4", 0, "", saved)
}

func TestRefusals(t *testing.T) {
	t.Parallel()

	const names = "Secrets for claude-code: new, work\n"

	taken := `[{"provider":"claude-code","name":"primary","secret_name":"new"}]`
	down := cmdutil.NewCodeError("server-unreachable", "No server.")

	for _, test := range []struct {
		server     fake
		args, want string
	}{
		{fake{}, "claude primary", `usage: unknown LLM provider "claude": use one of agy, anth`},
		{fake{}, "codex Primary", `usage: invalid LLM profile name "Primary": use 1 to 63 `},
		{fake{failing: "profiles", err: down}, work, "server-unreachable: No server.\n"},
		{fake{failing: "secrets", err: down}, work, "server-unreachable: No server.\n"},
		{fake{profiles: taken, failing: "secrets"}, work, "profile-exists: The LLM profile " +
			"claude-code:primary exists already, with the secret new. Choose another name: " +
			"afakt llm profile create claude-code primary-2 --secret work\n"},
		{fake{}, noSecret, "secret-required: An LLM profile needs a saved secret: " +
			"afakt llm profile create claude-code primary --secret SECRET. " + names},
		{fake{}, noSecret + " --secret none", "secret-not-found: The server has no secret none. " +
			names},
		{fake{}, "agy primary --secret chat", "secret-type-mismatch: The secret chat has the type " +
			"codex-login, and agy needs agy-login. The server has no usable secret for agy yet\n"},
	} {
		check(t, &test.server, test.args, 1, "error: "+test.want)
	}
}

// Once the profile exists, or may exist, each failure says so.
func TestAfterCreate(t *testing.T) {
	t.Parallel()

	stopped := cmdutil.NewCodeError("server-stopped", "It may have saved it.")
	check(t, &fake{failing: "create", err: stopped}, work, 1,
		"error: server-stopped: It may have saved it.\n", saved)
	check(t, &fake{failing: "view of llm_profile_1", err: stopped}, work, 1,
		"error: server-stopped: The "+unsure+". Don't create it again. ", saved)

	check(t, &fake{failing: "view of llm_profile_1", err: context.Canceled}, work, 2,
		"error: interrupted: the "+unsure, saved)
	check(t, &fake{view: `{"state":"not-loaded"}`}, work, 1, "error: not-loaded: "+exists, saved)

	//nolint:gosec // The keys are error codes.
	for reason, advice := range map[string]string{
		"secret-store-locked":      "Unlock your keychain, or choose Always Allow ",
		"secret-store-denied":      "macOS refused access to its secret. Restart the server, ",
		"secret-needs-rotation":    "Its secret no longer works. Use another name ",
		"secret-store-unavailable": "The server's log can say why\n",
	} {
		view := `{"state":"unavailable","state_reason":"` + reason + `"}`
		check(t, &fake{view: view}, work, 1,
			"error: "+reason+": "+exists+"it isn't ready. "+advice, saved)
	}
}

// A person has to learn about the window of macOS while it's open.
func TestSlowView(t *testing.T) {
	t.Parallel()

	//nolint:exhaustive // A time isn't an enumeration.
	for delay, want := range map[time.Duration]string{time.Second - 1: "", time.Second + 1: hint} {
		synctest.Test(t, func(t *testing.T) {
			check(t, &fake{view: ready, delay: delay}, work, 0, want, saved)
		})
	}
}
