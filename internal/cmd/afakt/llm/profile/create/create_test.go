// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"context"
	"encoding/json"
	"errors"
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
	done     = "Profile claude-code:primary is ready.\n"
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

type profile = factory.LLMProfile

// fake is a server that answers with JSON. Any method that isn't here panics, so a test
// fails if the command asks for a new sign-in.
type fake struct {
	factory.Server //exhaustruct:optional

	profiles, view, failing string        //exhaustruct:optional // failing is what gives err.
	delay                   time.Duration //exhaustruct:optional // Of the view.
	err                     error         //exhaustruct:optional
	created                 string        //exhaustruct:optional // The requests for a profile.
}

//nolint:ireturn // It returns records.
func answer[T any](server *fake, method, text string) (T, error) {
	var value T
	if server.failing == method {
		return value, errors.Join(server.err)
	}

	return value, errors.Join(json.Unmarshal([]byte(text), &value))
}

func (f *fake) LLMProfiles(context.Context) ([]profile, error) {
	return answer[[]profile](f, "profiles", "["+f.profiles+"]")
}

func (f *fake) Secrets(context.Context) ([]factory.Secret, error) {
	return answer[[]factory.Secret](f, "secrets", secrets)
}

func (f *fake) CreateLLMProfile(_ context.Context, kind, name, secretID string) (profile, error) {
	f.created += kind + " " + name + " " + secretID

	return answer[profile](f, "create", `{"id":"llm_profile_1"}`)
}

func (f *fake) ViewLLMProfile(_ context.Context, ref string) (profile, error) {
	<-time.After(f.delay)

	return answer[profile](f, "view of "+ref, f.view)
}

// check runs the command. It wants standard output and then standard error to be want if
// status is 0, and otherwise to start with it. created is what the server gets.
func check(t *testing.T, server *fake, args string, status int, want string, created ...string) {
	t.Helper()

	var deps factory.Factory

	deps.Server = server

	got, output := execute(t.Context(), deps, args)
	if got != status || !strings.HasPrefix(output, want) || (got == 0 && output != want) ||
		server.created != strings.Join(created, "") {
		t.Errorf("%s: %d, %q, want %q, created %q", args, got, output, want, server.created)
	}
}

// execute runs the command. It returns standard output and then standard error.
func execute(ctx context.Context, deps factory.Factory, args string) (int, string) {
	var stdout, stderr strings.Builder

	cmd := create.NewCmdCreate(deps, create.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(strings.Fields(args))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	//nolint:exhaustruct_v5 // Plain text is the default.
	status := cmdutil.Exit(cmd.ExecuteContext(ctx), &stderr, cmdutil.OutputMode{})

	return status, stdout.String() + stderr.String()
}

// Nothing here asks for a sign-in, also for the second profile with a secret.
func TestCreate(t *testing.T) {
	t.Parallel()

	others := `{"provider":"claude-code","name":"other"},{"provider":"codex","name":"primary"}`
	check(t, &fake{profiles: others, view: ready}, work, 0, done, saved)
	check(t, &fake{view: ready}, noSecret+" --secret secret_4", 0, done, saved)
}

func TestRefusals(t *testing.T) {
	t.Parallel()

	const (
		// Someone pasted a token where its name belongs. No message may repeat it.
		pasted = noSecret + " --secret sk-ant-oat01-made-up-for-this-test-only"
		names  = "Secrets for claude-code: new, work\n"
		inUse  = "error: profile-exists: The LLM profile claude-code:"
		taken  = " exists already, with the secret new. Choose another name"
		free   = "primary" + taken + ": afakt llm profile create claude-code primary-3 --secret "
	)

	long := strings.Repeat("a", 62) // With "-2", it's too long.
	used := `{"provider":"claude-code","name":"primary","secret_name":"new"},
		{"provider":"claude-code","name":"primary-2"},{"provider":"codex","name":"primary-3"},
		{"provider":"claude-code","name":"` + long + `","secret_name":"new"}`
	down := cmdutil.NewCodeError("server-unreachable", "No server.")

	check(t, &fake{}, "claude primary", 1, `error: usage: unknown LLM provider "claude": use one`)
	check(t, &fake{}, "codex Primary", 1, `error: usage: invalid LLM profile name "Primary": use`)

	for _, step := range []string{"profiles", "secrets"} {
		check(t, &fake{failing: step, err: down}, work, 1, "error: server-unreachable: No server.")
	}

	check(t, &fake{profiles: used}, noSecret+" --secret secret_4", 1, inUse+free+"work\n")
	check(t, &fake{profiles: used}, pasted, 1, inUse+free+"SECRET\n")
	check(t, &fake{profiles: used}, "claude-code "+long, 1, inUse+long+taken+"\n")
	check(t, &fake{}, noSecret, 1, "error: secret-required: An LLM profile needs a saved secret: "+
		"afakt llm profile create claude-code primary --secret SECRET. "+names)
	check(t, &fake{}, pasted, 1,
		"error: secret-not-found: The server has no secret with that name or ID. "+names)
	check(t, &fake{}, "agy primary --secret chat", 1, "error: secret-type-mismatch: "+
		"The secret chat has the type codex-login, and agy needs agy-login. "+
		"The server has no secret for agy yet. Only claude-code has a sign-in so far\n")
}

// Once the profile exists, or may exist, each failure says so.
func TestAfterCreate(t *testing.T) {
	t.Parallel()

	stopped := cmdutil.NewCodeError("server-stopped", "It may have saved it.")
	check(t, &fake{failing: "create", err: stopped}, work, 1,
		"error: server-stopped: The server has the secret work, but maybe not the LLM ", saved)
	check(t, &fake{failing: "create", err: context.Canceled}, work, 2,
		"error: interrupted: the server has the secret work, and may have saved the LLM ", saved)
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
	for delay, want := range map[time.Duration]string{time.Second - 1: done, time.Second + 1: done + hint} {
		synctest.Test(t, func(t *testing.T) {
			check(t, &fake{view: ready, delay: delay}, work, 0, want, saved)
		})
	}
}
