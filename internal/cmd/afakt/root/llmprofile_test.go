// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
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

const runCommand = "run"

var errBroken = errors.New("broken")

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/cmd/afakt/root:root_test --test_arg=-rapid.seed=SEED

// profileServer answers a request for a profile, and keeps the references it was asked for.
type profileServer struct {
	factory.Server //exhaustruct:optional

	answer func(context.Context) (factory.LLMProfile, error)
	asked  []string //exhaustruct:optional
}

func (s *profileServer) ViewLLMProfile(
	ctx context.Context, ref string,
) (factory.LLMProfile, error) {
	s.asked = append(s.asked, ref)

	return s.answer(ctx)
}

// launch runs `create` or `run` with a profile. It returns the ID and the profile of the
// workload that started, or "" if none did, with the status and the diagnostic.
func launch(
	ctx context.Context, verb, name string, server *profileServer,
) (string, int, string) {
	var (
		local          localWorkloads
		stdout, stderr strings.Builder
		deps           factory.Factory
	)

	deps.LocalWorkloads, deps.Server = &local, server
	deps.Stdout, deps.Stderr = &stdout, &stderr
	args := []string{"workload", verb, localFlag, "--llm-profile=" + name, "--", "true"}
	code := root.Execute(ctx, root.NewCmdRoot(deps), args)

	return strings.TrimSpace(local.id + " " + local.profile), code, stderr.String()
}

// answered is a server that answers with a profile in this state, as JSON.
func answered(profile string) *profileServer {
	return &profileServer{answer: func(context.Context) (factory.LLMProfile, error) {
		var answer factory.LLMProfile

		return answer, json.Unmarshal([]byte(profile), &answer)
	}}
}

func failed(err error) *profileServer {
	return &profileServer{answer: func(context.Context) (factory.LLMProfile, error) {
		var none factory.LLMProfile

		return none, err
	}}
}

// Only the state ready starts a workload. Any other one, and a server that gives no
// profile, ends the command before that, with the reason.
func TestLLMProfileStates(t *testing.T) {
	t.Parallel()

	const notReady = "profile-not-ready: The LLM profile claude-code:primary isn't ready: "

	for want, server := range map[string]*profileServer{
		"": answered(`{"state":"ready"}`),
		notReady + "not-loaded.": answered(`{"state":"not-loaded"}`),
		notReady + ".":           answered(`{}`),
		notReady + "unavailable, secret-store-locked.": answered(
			`{"state":"unavailable","state_reason":"secret-store-locked"}`),
		notReady + "unavailable, secret-store-denied.": answered(
			`{"state":"unavailable","state_reason":"secret-store-denied"}`),
		notReady + "unavailable, secret-store-unavailable.": answered(
			`{"state":"unavailable","state_reason":"secret-store-unavailable"}`),
		notReady + "unavailable, audit-unavailable.": answered(
			`{"state":"unavailable","state_reason":"audit-unavailable"}`),
		notReady + "needs-rotation, secret-needs-rotation.": answered(
			`{"state":"needs-rotation","state_reason":"secret-needs-rotation"}`),
		notReady + "needs-rotation, secret-missing.": answered(
			`{"state":"needs-rotation","state_reason":"secret-missing"}`),
		notReady + "secret-deleted, secret-deleted.": answered(
			`{"state":"secret-deleted","state_reason":"secret-deleted"}`),
		"profile-not-found: The afakt server has no LLM profile claude-code:primary.": failed(
			cmdutil.NewCodeError("profile-not-found", "no such LLM profile. Name another one")),
		"server-unreachable: No server": failed(
			cmdutil.NewCodeError("server-unreachable", "No server")),
		"failure: broken": failed(errBroken),
	} {
		for verb, status := range map[string]int{createCommand: 1, runCommand: 125} {
			started, code, diagnostic := launch(t.Context(), verb, "primary", server)

			right := started == "" && code == status && diagnostic == "error: "+want+"\n"
			if want == "" {
				right = started == exampleID+" claude-code:primary" && code == 0 && diagnostic == ""
			}

			if !right {
				t.Errorf("%s: started %q, status %d, %q, want %q", verb, started, code, diagnostic, want)
			}
		}
	}
}

// Whatever a person types, the server and the workload get claude-code:NAME with a
// valid name, or neither gets anything.
func TestLLMProfileNames(t *testing.T) {
	t.Parallel()

	names := rapid.OneOf(
		rapid.StringMatching(`[a-z][a-z0-9-]{0,62}`),
		rapid.StringMatching(`[a-z0-9:-]{0,65}`),
		rapid.SampledFrom([]string{
			"", " ", "claude-code:primary", "codex:primary", ":primary", "Primary", "primary\n",
			"../primary", "primary?x=1", "llm_profile_01h455vb4pex5vsknk084sn02q",
		}),
		rapid.String(),
	)

	rapid.Check(t, func(run *rapid.T) {
		name, server := names.Draw(run, "name"), answered(`{"state":"ready"}`)
		verb := rapid.SampledFrom([]string{createCommand, runCommand}).Draw(run, "verb")
		started, code, diagnostic := launch(t.Context(), verb, name, server)

		if llmprofile.CheckName(name) == nil {
			ref := "claude-code:" + name
			if code != 0 || started != exampleID+" "+ref || !slices.Equal(server.asked, []string{ref}) {
				run.Fatalf("status %d, asked for %q, started %q", code, server.asked, started)
			}

			return
		}

		if code == 0 || started != "" || len(server.asked) > 0 ||
			!strings.HasPrefix(diagnostic, "error: usage: --llm-profile needs ") {
			run.Fatalf("status %d, asked for %q, started %q, %q", code, server.asked, started, diagnostic)
		}
	})
}

// An interrupt ends a command that waits for a silent server at once, and starts nothing.
func TestLLMProfileInterrupt(t *testing.T) {
	t.Parallel()

	for _, verb := range []string{createCommand, runCommand} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			time.AfterFunc(time.Second, cancel)

			begin := time.Now()
			started, code, diagnostic := launch(ctx, verb, "primary", &profileServer{
				answer: func(ctx context.Context) (factory.LLMProfile, error) {
					var none factory.LLMProfile

					<-ctx.Done()

					return none, context.Cause(ctx)
				},
			})

			if took := time.Since(begin); took != time.Second || code != 2 || started != "" {
				t.Errorf("%s: %s, status %d, started %q, %q", verb, took, code, started, diagnostic)
			}
		})
	}
}
