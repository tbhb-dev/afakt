// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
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
) (workloads.BundleInfo, io.ReadCloser, error) {
	var info workloads.BundleInfo

	info.Source = where + " " + commit
	if commit == commits()[2] {
		return info, nil, errGit
	}

	return info, io.NopCloser(strings.NewReader("")), nil
}

// launches has the repositories, and what a model of them knows.
type launches struct {
	repositories *app.Repositories
	ids          []string
	waiting      map[string]entry
}

type entry struct {
	commit string
	end    time.Time
}

// Safety: a worker gets only the commit that the launch's request names, and only once.
// Liveness: nothing is left when the launch can't start anymore, also if nobody asks.
func TestRepositories(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		synctest.Test(t, func(t *testing.T) {
			all := &launches{app.NewRepositories(git{}), nil, map[string]entry{}}
			ctx := t.Context()

			trial.Repeat(map[string]func(*rapid.T){
				"submit": func(trial *rapid.T) { all.submit(trial) },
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

func (l *launches) submit(trial *rapid.T) {
	commit := rapid.SampledFrom(commits()).Draw(trial, "commit")
	launchID := "launch-" + strconv.Itoa(len(l.ids))

	l.repositories.Add(launchID, folder, commit)
	l.ids = append(l.ids, launchID)
	l.waiting[launchID] = entry{commit, time.Now().Add(lifetime)}
}

// ask asks twice at the same time.
func (l *launches) ask(ctx context.Context, trial *rapid.T) {
	launchID := unknownRef
	if len(l.ids) != 0 {
		launchID = rapid.SampledFrom(l.ids).Draw(trial, "launch")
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
	info, _, err := l.repositories.Bundle(ctx, launchID)
	if errors.Is(err, workloads.ErrNoRepository) {
		return false
	}

	if info.Source != folder+" "+commit || errors.Is(err, errGit) != (commit == commits()[2]) {
		trial.Errorf("%s: got %+v, %v", launchID, info, err)
	}

	return true
}
