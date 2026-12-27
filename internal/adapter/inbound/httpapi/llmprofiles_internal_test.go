// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/launch"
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
type launchable func(workload.AgentLaunch)

func (launchable) Get(context.Context, string, llmprofile.Lookup) (llmprofile.View, error) {
	var view llmprofile.View

	view.State = llmprofile.StateReady

	return view, nil
}

func (start launchable) Start(_ context.Context, asked workload.AgentLaunch) error {
	start(asked)

	return nil
}

func (launchable) Result(context.Context, string) (workload.AgentResult, error) {
	return workload.AgentResult{}, workload.ErrLaunchNotFound
}

// No request brings an invalid launch to Temporal.
func FuzzLaunchRequest(f *testing.F) {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		asked, err := decodeLaunch(checker, raw)
		if err != nil {
			return
		}

		outside := launchable(func(got workload.AgentLaunch) {
			if got.Validate() != nil || !jsontext.Value(raw).IsValid() {
				t.Error("an invalid launch started")
			}
		})
		launches := launch.Service{ProjectID: "project_1", Profiles: outside, Launches: outside}

		_, err = launches.Submit(t.Context(), asked)
		if err != nil && !errors.Is(err, workload.ErrInvalidLaunch) {
			t.Error(err)
		}
	})
}
