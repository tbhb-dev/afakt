// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest_test

import (
	"slices"
	"testing"
	"testing/synctest"

	"go.tbhb.dev/afakt/internal/guestclient"
)

// The guest hydrates a workspace, and says what it started with.
func TestHydrate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session
		branch, create := "agent/fix", true

		answer, err := session.HydrateWorkspaceWithResponse(t.Context(), guestclient.Hydrate{
			Uid: 1000, Gid: 1000, Names: nil,
			Git: &guestclient.HydrateGit{
				Repository: "https://example.test/widgets.git", Ref: nil, Branch: &branch,
				CreateBranch: &create,
			},
		})
		if err != nil || answer.JSON200 == nil || answer.JSON200.Commit == nil ||
			answer.JSON200.Branch == nil || *answer.JSON200.Branch != branch {
			t.Fatalf("hydrate = %+v, %v", answer, err)
		}

		hydratesEmpty(t, session)

		asked, _ := fake.notes()
		want := []string{"hydrate https://example.test/widgets.git", "hydrate"}

		if !slices.Equal(asked[max(0, len(asked)-len(want)):], want) {
			t.Errorf("the guest was asked for %v", asked)
		}
	})
}

// hydratesEmpty hydrates an empty workspace, whose answer has no commit.
func hydratesEmpty(t *testing.T, session *guestclient.Session) {
	t.Helper()

	empty, err := session.HydrateWorkspaceWithResponse(t.Context(),
		guestclient.Hydrate{Uid: 0, Gid: 0, Names: nil, Git: nil})
	if err != nil || empty.JSON200 == nil || empty.JSON200.Commit != nil ||
		empty.JSON200.Branch != nil {
		t.Fatalf("hydrate an empty workspace = %+v, %v", empty, err)
	}
}

// Safety: a request that could hurt the disk never reaches the guest's work.
func TestHydrateRefuses(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session
		option := &guestclient.HydrateGit{
			Repository: "--upload-pack=evil", Ref: nil, Branch: nil, CreateBranch: nil,
		}

		for _, request := range []guestclient.Hydrate{
			{Uid: -1, Gid: 0, Names: nil, Git: nil},
			{Uid: 0, Gid: 0, Names: nil, Git: option},
		} {
			_, err := session.HydrateWorkspaceWithResponse(t.Context(), request)
			if status, reason := refused(err); status != 400 || reason != "invalid_params" {
				t.Errorf("want a refusal, got %v", err)
			}
		}

		if asked, _ := fake.notes(); slices.Contains(asked, "hydrate") {
			t.Errorf("the guest was asked for %v", asked)
		}
	})
}
