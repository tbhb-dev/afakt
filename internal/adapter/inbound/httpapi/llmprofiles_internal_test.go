// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"io"
	"strings"
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	app "go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// The parsers of a change take only what profileTag writes, and only a secret's ID.
func FuzzParseChange(f *testing.F) {
	f.Fuzz(func(t *testing.T, tag, patch string) {
		seen, err := parseTag(tag)
		if err == nil && (profileTag(seen) != tag || seen.Revision-1 >= 1<<63-1) {
			t.Errorf("the tag %q became %+v", tag, seen)
		}

		secretID, err := parsePatch([]byte(patch))
		if err == nil && !strings.HasPrefix(secretID, "secret_") {
			t.Errorf("the patch %q became %q", patch, secretID)
		}
	})
}

// launchable has a ready profile, and passes on what would reach Temporal.
type launchable func(agent.Launch)

func (launchable) Get(context.Context, string, llmprofile.Lookup) (llmprofile.View, error) {
	var view llmprofile.View

	view.State = llmprofile.StateReady

	return view, nil
}

func (launchable) Check(context.Context, string, string) error { return nil }

func (launchable) Bundle(
	context.Context, string, string,
) (workload.BundleInfo, io.ReadCloser, error) {
	return workload.BundleInfo{}, nil, agent.ErrLaunchNotFound
}

func (start launchable) Start(_ context.Context, asked agent.Launch) error {
	start(asked)

	return nil
}

func (launchable) Result(context.Context, string) (agent.Result, error) {
	return agent.Result{}, agent.ErrLaunchNotFound
}

// No request brings an invalid launch to Temporal.
func FuzzLaunchRequest(f *testing.F) {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		asked, folder, err := decodeLaunch(checker, raw)
		if err != nil {
			return
		}

		outside := launchable(func(got agent.Launch) {
			if got.Validate() != nil || !jsontext.Value(raw).IsValid() {
				t.Error("an invalid launch started")
			}
		})
		launches := app.Service{
			ProjectID: "project_1", Profiles: outside, Launches: outside,
			Repositories: app.NewRepositories(outside),
		}

		_, err = launches.Submit(t.Context(), asked, folder)
		if err != nil && !errors.Is(err, agent.ErrInvalidLaunch) {
			t.Error(err)
		}
	})
}
