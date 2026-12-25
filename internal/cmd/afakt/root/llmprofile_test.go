// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/cmd/afakt/root:root_test --test_arg=-rapid.seed=SEED

const ready = `{"state":"ready"}`

// launchers are the commands that start a workload, and their status when afakt fails.
func launchers() map[string]int { return map[string]int{createCommand: 1, "run": 125} }

// profileServer answers a request for a profile with JSON and an error, or never if it
// has neither. It keeps the references that it was asked for.
type profileServer struct {
	factory.Server //exhaustruct:optional

	profile string   //exhaustruct:optional
	err     error    //exhaustruct:optional
	asked   []string //exhaustruct:optional
}

func (s *profileServer) ViewLLMProfile(
	ctx context.Context, ref string,
) (factory.LLMProfile, error) {
	var profile factory.LLMProfile

	s.asked = append(s.asked, ref)

	switch {
	case s.err != nil:
		return profile, s.err
	case s.profile == "":
		<-ctx.Done()

		return profile, context.Cause(ctx)
	}

	return profile, json.Unmarshal([]byte(s.profile), &profile)
}

// launch returns the ID and the profile of the workload that the command started, or ""
// if it started none, with the status and the diagnostic.
func launch(ctx context.Context, verb, name string, server *profileServer) (string, int, string) {
	var (
		local          localWorkloads
		stdout, stderr strings.Builder
		deps           factory.Factory
	)

	deps.LocalWorkloads, deps.Server = &local, server
	deps.Stdout, deps.Stderr = &stdout, &stderr
	args := append(strings.Fields("workload "+verb+" --local"), "--llm-profile="+name, "--", "id")
	code := root.Execute(ctx, root.NewCmdRoot(deps), args)

	return local.id + local.profile, code, stderr.String()
}

// Unless the server says that the profile is ready, no workload starts, and the command
// says why.
func TestLLMProfileStates(t *testing.T) {
	t.Parallel()

	const missing = "profile-not-found"

	servers := map[string]*profileServer{
		missing + ": The afakt server has no LLM profile claude-code:primary.": {
			err: cmdutil.NewCodeError(missing, "none. Name another one"),
		},
		"server-unreachable: No server": {
			err: cmdutil.NewCodeError("server-unreachable", "No server"),
		},
		"interrupted: context canceled": {err: context.Canceled},
	}

	for _, state := range []string{
		"", "not-loaded", "unavailable, secret-store-locked", "unavailable, secret-store-denied",
		"unavailable, secret-store-unavailable", "unavailable, audit-unavailable",
		"needs-rotation, secret-needs-rotation", "needs-rotation, secret-missing",
		"secret-deleted, secret-deleted",
	} {
		body := fmt.Sprintf(`{"state":%q}`, state)
		if name, reason, ok := strings.Cut(state, ", "); ok {
			body = fmt.Sprintf(`{"state":%q,"state_reason":%q}`, name, reason)
		}

		want := "profile-not-ready: The LLM profile claude-code:primary isn't ready: " + state + "."
		servers[want] = &profileServer{profile: body}
	}

	for want, server := range servers {
		for verb, status := range launchers() {
			if errors.Is(server.err, context.Canceled) {
				status = 2
			}

			started, code, diagnostic := launch(t.Context(), verb, "primary", server)
			if started != "" || code != status || diagnostic != "error: "+want+"\n" {
				t.Errorf("%s: started %q, status %d, %q", verb, started, code, diagnostic)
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
		rapid.SampledFrom(
			[]string{"", " ", "claude-code:primary", ":primary", "primary\n", "../a"},
		),
		rapid.String(),
	)

	rapid.Check(t, func(run *rapid.T) {
		name, server := names.Draw(run, "name"), &profileServer{profile: ready}
		valid, ref := llmprofile.CheckName(name) == nil, "claude-code:"+name

		for verb, status := range launchers() {
			server.asked = nil

			started, code, diagnostic := launch(t.Context(), verb, name, server)
			if valid &&
				(code != 0 || started != exampleID+ref || !slices.Equal(server.asked, []string{ref})) ||
				!valid && (code != status || started != "" || len(server.asked) > 0 ||
					!strings.HasPrefix(diagnostic, "error: usage: --llm-profile needs ")) {
				run.Fatalf("%s: status %d, asked %q, started %q", verb, code, server.asked, started)
			}
		}
	})
}

// An interrupt ends the wait for a silent server at once, and no workload starts.
func TestLLMProfileInterrupt(t *testing.T) {
	t.Parallel()

	for verb := range launchers() {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeoutCause(t.Context(), time.Second, context.Canceled)
			defer cancel()

			begin := time.Now()

			started, code, _ := launch(ctx, verb, "primary", new(profileServer))
			if took := time.Since(begin); took != time.Second || code != 2 || started != "" {
				t.Errorf("%s: %s, status %d, started %q", verb, took, code, started)
			}
		})
	}
}
