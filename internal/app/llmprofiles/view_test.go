// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmprofiles //nolint:testpackage // Shares its fixture with the tests that look into memory.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/safego"
)

var errDatabase = fmt.Errorf("%w: disk I/O error", port.ErrDatabaseUnavailable)

// wantGet expects this view of the fixture's profile, after so many reads in all.
func (f *resolving) wantGet(
	ctx context.Context, t *testing.T,
	state llmprofile.State, reason llmprofile.Reason, reads int64,
) {
	t.Helper()

	view, err := f.svc.Get(ctx, testProject, refKey(f.profile.Ref))
	if err != nil || view.Record.Profile.ID != f.profile.ID ||
		view.State != state || view.Reason != reason || f.reads.Load() != reads {
		t.Errorf("Get() = %+v, %v after %d reads, want (%s, %s) after %d",
			view, err, f.reads.Load(), state, reason, reads)
	}

	if record := view.Record; (state == llmprofile.StateSecretDeleted) !=
		(record.SecretState == secret.Deleted) {
		t.Errorf("Get() = %s for the outdated record %+v", state, record)
	}

	wantNoValue(t, view)
}

// wantList expects these states, the newest profile first, and no read of a value.
func (f *resolving) wantList(t *testing.T, secretID string, want ...llmprofile.State) {
	t.Helper()

	reads := f.reads.Load()
	views, err := f.svc.List(t.Context(), testProject, secretID)

	got := make([]llmprofile.State, 0, len(views))
	for _, view := range views {
		got = append(got, view.State)
	}

	if err != nil || !slices.Equal(got, want) || f.reads.Load() != reads {
		t.Errorf("List() = %v, %v after %d reads, want %v", got, err, f.reads.Load()-reads, want)
	}

	wantNoValue(t, views)
}

func TestStatesOfSecrets(t *testing.T) {
	t.Parallel()

	for _, item := range []struct {
		secret      secret.State
		listed, got llmprofile.State
		reason      llmprofile.Reason
	}{
		{secret.Ready, llmprofile.StateNotLoaded, llmprofile.StateReady, ""},
		{secret.Unchecked, llmprofile.StateNotLoaded, llmprofile.StateReady, ""},
		{
			secret.Deleted, llmprofile.StateSecretDeleted, llmprofile.StateSecretDeleted,
			llmprofile.ReasonSecretDeleted,
		},
		{
			secret.NeedsRotation, llmprofile.StateNeedsRotation, llmprofile.StateNeedsRotation,
			llmprofile.ReasonSecretNeedsRotation,
		},
		{
			secret.Missing, llmprofile.StateNeedsRotation, llmprofile.StateNeedsRotation,
			llmprofile.ReasonSecretMissing,
		},
	} {
		fix, reads := newResolving(t), int64(0)
		if item.got == llmprofile.StateReady {
			reads = 1
		}

		fix.set(fix.first, 1, item.secret)
		fix.wantList(t, "", item.listed)
		fix.wantGet(t.Context(), t, item.got, item.reason, reads)
		fix.wantList(t, "", item.got)
	}
}

func TestStatesOfFailedLoads(t *testing.T) {
	t.Parallel()

	for _, item := range []struct {
		change func(*resolving)
		state  llmprofile.State
		reason llmprofile.Reason
		reads  int64
	}{
		{
			func(f *resolving) { f.Fail(port.ErrSecretStoreLocked) },
			llmprofile.StateUnavailable, llmprofile.ReasonSecretStoreLocked, 1,
		},
		{
			func(f *resolving) { f.Fail(port.ErrSecretStoreUnanswered) },
			llmprofile.StateUnavailable, llmprofile.ReasonSecretStoreUnanswered, 1,
		},
		{
			func(f *resolving) { f.Fail(port.ErrSecretStoreDenied) },
			llmprofile.StateUnavailable, llmprofile.ReasonSecretStoreDenied, 1,
		},
		{
			func(f *resolving) { f.Fail(port.ErrSecretStoreUnavailable) },
			llmprofile.StateUnavailable, llmprofile.ReasonSecretStoreUnavailable, 1,
		},
		{
			func(f *resolving) { f.Fail(port.ErrSecretNotFound) },
			llmprofile.StateNeedsRotation, llmprofile.ReasonSecretMissing, 1,
		},
		{
			func(f *resolving) { f.lockErr = ownership.ErrServerLockLost },
			llmprofile.StateUnavailable, llmprofile.ReasonSecretStoreUnavailable, 0,
		},
		{
			func(f *resolving) { f.auditErr = errDatabase },
			llmprofile.StateUnavailable, llmprofile.ReasonAuditUnavailable, 0,
		},
		{ // Someone deletes the secret after the first read of the profile.
			func(f *resolving) { f.onGrant = func() { f.set(f.first, 1, secret.Deleted) } },
			llmprofile.StateSecretDeleted, llmprofile.ReasonSecretDeleted, 0,
		},
	} {
		fix := newResolving(t)
		item.change(fix)
		fix.wantGet(t.Context(), t, item.state, item.reason, item.reads)
	}
}

func TestGetErrors(t *testing.T) {
	t.Parallel()

	for want, change := range map[error]func(*resolving){
		llmprofile.ErrNotFound: func(f *resolving) { f.profile.Ref.Name = "unknown" },
		errDatabase:            func(f *resolving) { f.lockErr = errDatabase },
		safego.ErrPanic:        func(f *resolving) { f.onGrant = func() { panic(valuePrefix) } },
		context.Canceled:       func(f *resolving) { f.store.readErr = context.Canceled },
	} {
		fix := newResolving(t)
		change(fix)

		ctx, cancel := context.WithCancel(t.Context())
		if errors.Is(want, context.Canceled) {
			cancel() // Before the profile was read, so there's nothing to view.
		}

		view, err := fix.svc.Get(ctx, testProject, refKey(fix.profile.Ref))
		wantErr(t, "Get", err, want)
		wantNoValue(t, view, err)
		cancel()
	}
}

func TestGetStopsWaiting(t *testing.T) {
	t.Parallel()

	const patience = 35 * time.Second

	for name, limit := range map[string]func(context.Context) (context.Context, func()){
		"deadline": func(ctx context.Context) (context.Context, func()) {
			return context.WithTimeout(ctx, patience)
		},
		"cancel": func(ctx context.Context) (context.Context, func()) {
			ctx, cancel := context.WithCancel(ctx)
			time.AfterFunc(patience, cancel)

			return ctx, cancel
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				fix, start := newResolving(t), time.Now()
				open := fix.hold()

				ctx, cancel := limit(t.Context())
				defer cancel()

				fix.wantGet(ctx, t, llmprofile.StateUnavailable,
					llmprofile.ReasonSecretStoreUnavailable, 1)

				if waited := time.Since(start); waited != patience {
					t.Errorf("Get() took %s, want %s", waited, patience)
				}

				open()
				synctest.Wait()
				fix.wantGet(t.Context(), t, llmprofile.StateReady, "", 1)
			})
		})
	}
}

func TestReadyOutlivesTheStore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fix := newResolving(t)

		time.Sleep(time.Second) // IDs sort by time.
		mustCreate(t, fix.svc, altProfile, fix.second)
		fix.wantGet(t.Context(), t, llmprofile.StateReady, "", 1)
		fix.Fail(port.ErrSecretStoreLocked)
		fix.wantGet(t.Context(), t, llmprofile.StateReady, "", 1)
		fix.wantList(t, "", llmprofile.StateNotLoaded, llmprofile.StateReady)
		fix.wantList(t, fix.first, llmprofile.StateReady)

		fix.svc.EvictSecret(fix.first)
		fix.wantList(t, fix.first, llmprofile.StateNotLoaded)

		fix.store.listErr = errDatabase
		_, err := fix.svc.List(t.Context(), testProject, "")
		wantErr(t, "List", err, errDatabase)
	})
}

func TestDeleteDropsUnusedSecret(t *testing.T) {
	t.Parallel()

	fix, ctx := newResolving(t), t.Context()
	remove := func(profile llmprofile.Profile, want bool) {
		t.Helper()

		err := fix.svc.Delete(ctx, testProject, refKey(profile.Ref), profile.ID, 1)
		if err != nil || fix.svc.memory.has(loadKey{fix.first, 1}) != want {
			t.Errorf("Delete(%s) = %v, want the value in memory: %t", profile.Ref, err, want)
		}
	}

	other := mustCreate(t, fix.svc, altProfile, fix.first).Record.Profile
	fix.wantGet(ctx, t, llmprofile.StateReady, "", 1)
	remove(other, true)
	remove(fix.profile, false)

	// Without the list, the value goes, because nobody knows who else needs it.
	fix = newResolving(t)

	other = mustCreate(t, fix.svc, altProfile, fix.first).Record.Profile
	fix.store.listErr = errDatabase
	fix.wantGet(ctx, t, llmprofile.StateReady, "", 1)
	remove(other, false)
}

// The profile says that the provider refused its secret exactly while the last answer
// about the current version did. Late answers about older versions change nothing, and
// neither do answers about a secret that the profile no longer has.
func TestNotedAnswers(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		fix, revision := newResolving(t), uint64(1)
		used, current := fix.first, map[string]uint64{fix.first: 1, fix.second: 1}
		last := map[string]map[uint64]bool{fix.first: {}, fix.second: {}}

		for range rapid.IntRange(1, 12).Draw(run, "steps") {
			one := rapid.SampledFrom([]string{fix.first, fix.second}).Draw(run, "secret")
			steps := []string{"answer", "rotate", "evict", "change"}

			switch rapid.SampledFrom(steps).Draw(run, "step") {
			case "change":
				fix.update(t, revision, one, llmprofile.StateNotLoaded)
				used, revision = one, revision+1
			case "rotate":
				current[one]++
				fix.set(one, current[one], secret.Ready)
			case "evict":
				fix.svc.EvictSecret(one)
				clear(last[one])
			default:
				version := rapid.Uint64Range(1, current[one]).Draw(run, "version")
				last[one][version] = rapid.Bool().Draw(run, "refused")
				fix.svc.NoteAnswer(one, version, last[one][version])
			}

			views, err := fix.svc.List(t.Context(), testProject, "")
			if err != nil || views[0].State != llmprofile.StateNotLoaded ||
				(views[0].Reason == llmprofile.ReasonSecretRefused) != last[used][current[used]] {
				run.Fatalf("%s after the answers %v: %+v, %v", used, last, views, err)
			}
		}
	})
}
