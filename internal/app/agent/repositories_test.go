// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/agent"
	domain "go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	folder   = "/Users/person/plans"
	lifetime = time.Hour + 2*time.Minute // From the submission.
)

var errGit = errors.New("git failed in " + folder)

// git is a fake that refuses each commit but the good ones, and breaks for the last one.
type git struct{}

func commits() []string {
	return []string{strings.Repeat("a", 40), strings.Repeat("b", 64), strings.Repeat("f", 40)}
}

func (git) Check(_ context.Context, where, commit string) error {
	if where != folder || strings.HasPrefix(commit, "0") {
		return errGit
	}

	return nil
}

func (git) Bundle(
	_ context.Context, where, commit string,
) (workload.BundleInfo, io.ReadCloser, error) {
	var info workload.BundleInfo

	info.Source = where + " " + commit
	if commit == commits()[2] {
		return info, nil, errGit
	}

	return info, io.NopCloser(strings.NewReader("")), nil
}

// launches is the server's service, and what a model of it knows.
type launches struct {
	agent.Service

	outside *outside
	waiting map[string]entry
}

type entry struct {
	commit string
	end    time.Time
}

func newLaunches() *launches {
	fake := &outside{llmprofile.StateReady, nil, nil, false, nil, nil}

	return &launches{agent.Service{
		ProjectID: projectID, Profiles: fake, Launches: fake,
		Repositories: agent.NewRepositories(git{}),
	}, fake, map[string]entry{}}
}

// Safety: a worker gets only the commit that the launch's request names, and only once.
// Liveness: nothing is left when the launch can't start anymore, also if nobody asks.
func TestRepositories(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		synctest.Test(t, func(t *testing.T) {
			all := newLaunches()
			ctx := t.Context()

			trial.Repeat(map[string]func(*rapid.T){
				"submit": func(trial *rapid.T) { all.submit(ctx, trial) },
				"ask":    func(trial *rapid.T) { all.ask(ctx, trial) },
				"wait": func(trial *rapid.T) {
					time.Sleep(
						time.Duration(rapid.IntRange(1, 40).Draw(trial, "minutes")) * time.Minute,
					)
					synctest.Wait()
				},
			})
			time.Sleep(lifetime) // For the timers. A bubble can't end before them.
		})
	})
}

func (l *launches) submit(ctx context.Context, trial *rapid.T) {
	launch := asked()
	launch.RepositoryCommit = rapid.SampledFrom(commits()).Draw(trial, "commit")
	// The worker can ask in any case, because the launch may run.
	l.outside.startErr = rapid.SampledFrom([]error{nil, errOutside}).Draw(trial, "start")

	launchID, err := l.Submit(ctx, launch, folder)
	if launchID == "" || !errors.Is(err, l.outside.startErr) {
		trial.Fatalf("got %q, %v", launchID, err)
	}

	l.waiting[launchID] = entry{launch.RepositoryCommit, time.Now().Add(lifetime)}
}

// ask asks twice at the same time.
func (l *launches) ask(ctx context.Context, trial *rapid.T) {
	launchID := "unknown"
	if started := l.outside.started; len(started) != 0 {
		launchID = rapid.SampledFrom(started).Draw(trial, "launch").LaunchID
	}

	want, found := l.waiting[launchID]
	answers := make(chan bool, 2)

	for range cap(answers) {
		go func() { answers <- l.gets(ctx, trial, launchID, want.commit) }()
	}

	first, second := <-answers, <-answers
	if first && second || (first || second) != (found && time.Now().Before(want.end)) {
		trial.Fatalf("%s, waiting: %t: got %t and %t", launchID, found, first, second)
	}

	delete(l.waiting, launchID)
}

// gets says whether the launch still had a repository, which has to be the right one.
func (l *launches) gets(ctx context.Context, trial *rapid.T, launchID, commit string) bool {
	info, _, err := l.Repositories.Bundle(ctx, launchID)
	if errors.Is(err, domain.ErrNoRepository) {
		return false
	}

	if info.Source != folder+" "+commit || errors.Is(err, errGit) != (commit == commits()[2]) {
		trial.Errorf("%s: got %+v, %v", launchID, info, err)
	}

	return true
}

// A launch whose repository can't be used never starts, and nobody has to unlock the
// keychain for it.
func TestRepositoryRefusal(t *testing.T) {
	t.Parallel()

	good := commits()[0]

	for name, test := range map[string]struct {
		folder, commit string
		want           error
	}{
		"no commit":       {folder, "", domain.ErrInvalidLaunch},
		"no folder":       {"", good, domain.ErrInvalidLaunch},
		"relative folder": {"plans", good, domain.ErrInvalidLaunch},
		"short commit":    {folder, "abc", domain.ErrInvalidLaunch},
		"other folder":    {"/tmp", good, domain.ErrUnsupportedRepository},
		"unknown commit":  {folder, strings.Repeat("0", 40), domain.ErrUnsupportedRepository},
	} {
		synctest.Test(t, func(t *testing.T) {
			all := newLaunches()
			all.outside.state = llmprofile.StateNotLoaded // Would be the error after the check.

			launch := asked()
			launch.RepositoryCommit = test.commit
			launchID, err := all.Submit(t.Context(), launch, test.folder)

			if launchID != "" || !errors.Is(err, test.want) || len(all.outside.started) != 0 ||
				strings.Contains(err.Error(), folder) {
				t.Errorf("%s: got %q, %v", name, launchID, err)
			}
		})
	}
}
