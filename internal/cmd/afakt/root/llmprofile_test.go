// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/cmd/afakt/root:root_test --test_arg=-rapid.seed=SEED

// launchers are the commands that start a workload, and their status when afakt fails.
func launchers() map[string]int { return map[string]int{"create --local": 1, "run --local": 125} }

// profiles is a server that answers a request for a profile with JSON or an error, and
// never if it has neither. It keeps the references that it was asked for.
type profiles struct {
	factory.Server //exhaustruct:optional

	profile string   //exhaustruct:optional
	err     error    //exhaustruct:optional
	asked   []string //exhaustruct:optional
}

func (s *profiles) ViewLLMProfile(ctx context.Context, ref string) (factory.LLMProfile, error) {
	var profile factory.LLMProfile

	s.asked = append(s.asked, ref)

	switch {
	case s.err != nil:
		return profile, s.err
	case s.profile == "":
		<-ctx.Done()

		return profile, errors.Join(context.Cause(ctx))
	}

	return profile, errors.Join(json.Unmarshal([]byte(s.profile), &profile))
}

// launch returns the profile of the workload that the command started, or "" if it
// started none, with the status and the diagnostic.
func launch(ctx context.Context, verb, name string, server *profiles) (string, int, string) {
	var (
		local          localWorkloads
		stdout, stderr strings.Builder
		deps           factory.Factory
	)

	deps.LocalWorkloads, deps.Server = &local, server
	deps.Stdout, deps.Stderr = &stdout, &stderr

	args := append(strings.Fields("workload "+verb), "--llm-profile="+name, "--", "id")
	code := root.Execute(ctx, root.NewCmdRoot(deps), args)

	if local.id != "" && local.profile == "" {
		return "a workload without a profile", code, stderr.String()
	}

	return local.profile, code, stderr.String()
}

// Unless the server says that the profile is ready, no workload starts, and the command
// says why. An interrupt ends the wait for a silent server at once.
func TestLLMProfileStates(t *testing.T) {
	t.Parallel()

	const missing, silent = "profile-not-found", "interrupted: context canceled"

	servers := map[string]*profiles{
		silent: new(profiles),
		missing + ": The afakt server has no LLM profile claude-code:primary. " +
			"Create it: afakt llm profile create claude-code primary": {
			err: cmdutil.NewCodeError(missing, "none. Name another one"),
		},
		"server-unreachable: none": {err: cmdutil.NewCodeError("server-unreachable", "none")},
	}

	for _, state := range []string{
		"", "not-loaded", "unavailable, secret-store-locked", "unavailable, secret-store-denied",
		"unavailable, secret-store-unavailable", "unavailable, audit-unavailable",
		"needs-rotation, secret-needs-rotation", "needs-rotation, secret-missing",
		"secret-deleted, secret-deleted", "unavailable, secret-store-unanswered",
	} {
		body := fmt.Sprintf(`{"state":%q}`, state)
		if name, reason, ok := strings.Cut(state, ", "); ok {
			body = fmt.Sprintf(`{"state":%q,"state_reason":%q}`, name, reason)
		}

		want := "profile-not-ready: The LLM profile claude-code:primary isn't ready: " + state + "."
		servers[want] = &profiles{profile: body}
	}

	for want, server := range servers {
		for verb, status := range launchers() {
			if want == silent {
				status = 2
			}

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeoutCause(t.Context(), time.Second, context.Canceled)
				defer cancel()

				begin := time.Now()
				started, code, diagnostic := launch(ctx, verb, "primary", server)

				if started != "" || code != status || diagnostic != "error: "+want+"\n" ||
					time.Since(begin) > time.Second {
					t.Errorf("%s: started %q, status %d, %q", verb, started, code, diagnostic)
				}
			})
		}
	}
}

// Whatever a person types, the server and the workload get claude-code:NAME for a
// plain valid name, codex:NAME for a valid Codex reference, or neither gets anything.
func TestLLMProfileNames(t *testing.T) {
	t.Parallel()

	names := rapid.OneOf(
		rapid.StringMatching(`[a-z][a-z0-9-]{0,62}`),
		rapid.StringMatching(`codex:[a-z][a-z0-9-]{0,62}`),
		rapid.StringMatching(`[a-z0-9:-]{0,65}`),
		rapid.SampledFrom([]string{
			"", " ", ":primary", "codex:", "codex:Primary", "claude-code:primary",
			"agy:primary", "codex:a:b", "primary\n", "../a",
		}),
		rapid.String(),
	)

	rapid.Check(t, func(run *rapid.T) {
		name := names.Draw(run, "name")
		wantRef := ""

		switch {
		case strings.HasPrefix(name, "codex:") &&
			llmprofile.CheckName(strings.TrimPrefix(name, "codex:")) == nil:
			wantRef = name
		case llmprofile.CheckName(name) == nil:
			wantRef = "claude-code:" + name
		}

		for verb, status := range launchers() {
			server := &profiles{profile: `{"state":"ready"}`}
			started, code, _ := launch(t.Context(), verb, name, server)

			want := fmt.Sprintf(`"", [], %d`, status)
			if wantRef != "" {
				want = fmt.Sprintf("%q, %q, 0", wantRef, []string{wantRef})
			}

			if got := fmt.Sprintf("%q, %q, %d", started, server.asked, code); got != want {
				run.Fatalf("%s (%q): got %s, want %s", verb, name, got, want)
			}
		}
	})
}

// ReadyLLMProfile refuses unsupported references directly, and a missing Codex
// profile directs the person to create a codex profile.
func TestCodexLLMProfile(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{"agy:primary", "claude-code:primary", "codex:Bad"} {
		server := &profiles{profile: `{"state":"ready"}`}

		_, err := factory.ReadyLLMProfile(t.Context(), server, bad)
		if err == nil {
			t.Errorf("ReadyLLMProfile(%q): got nil, want error", bad)
		}
	}

	server := &profiles{err: cmdutil.NewCodeError("profile-not-found", "none. Name another one")}
	started, code, diag := launch(t.Context(), "create --local", "codex:primary", server)
	want := "error: profile-not-found: The afakt server has no LLM profile codex:primary. " +
		"Create it: afakt llm profile create codex primary\n"

	if started != "" || code != 1 || diag != want {
		t.Errorf("missing codex profile: started %q, status %d, %q", started, code, diag)
	}
}
