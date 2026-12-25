// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmprofiles //nolint:testpackage // The tests look into memory.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/safego"
)

const valuePrefix = "made-up-"

// resolving is a service with the profile claude-code:primary for the first
// secret. It stands in for the audit log, the server's lock, and the value store.
type resolving struct {
	*secretstoretest.Fake
	port.SecretAuditLog

	svc           *Service
	store         *memoryStore
	profile       llmprofile.Profile
	first, second string
	onGrant       func()        // Runs before a grant reads the secret's record.
	lockErr       error         // What the server's lock says.
	auditErr      error         // What the audit log says.
	gate          chan struct{} // Holds each read of a value until it closes.
	reads         atomic.Int64  // A caller that left can count while a load runs.
	audits        atomic.Int64
}

func newResolving(t *testing.T) *resolving {
	t.Helper()

	var fix resolving

	fix.store, _, fix.first, fix.second = newFixture(t)
	fix.Fake, fix.onGrant = secretstoretest.NewFake(0), func() {}
	fix.hold()()

	log := slog.New(slog.DiscardHandler)
	fix.svc = New(fix.store, fix.store, secrets.New(fix.store, &fix, &fix, &fix, log, "d1"))
	fix.profile = mustCreate(t, fix.svc, primaryProfile, fix.first).Record.Profile
	fix.set(fix.first, 1, secret.Ready)
	fix.set(fix.second, 1, secret.Ready)

	return &fix
}

func (f *resolving) AppendSecretAudit(context.Context, secret.AuditEntry) error {
	f.audits.Add(1)

	return f.auditErr
}

func (*resolving) Release() error { return nil }

func (f *resolving) Held(context.Context) error {
	f.onGrant()

	return f.lockErr
}

func (f *resolving) Get(ctx context.Context, key string) ([]byte, error) {
	f.reads.Add(1)
	<-f.gate

	return f.Fake.Get(ctx, key) //nolint:wrapcheck // The fake's own error.
}

// hold makes the next reads wait until the returned function runs.
func (f *resolving) hold() func() {
	gate := make(chan struct{})
	f.gate = gate

	return func() { close(gate) }
}

// set changes the secret's record, and stores the value of a new version.
func (f *resolving) set(secretID string, version uint64, state secret.State) {
	record := f.store.secrets[secretID]
	record.Version, record.State = version, state
	f.store.secrets[secretID] = record

	value := fmt.Sprint(valuePrefix, secretID, version)
	_ = f.Put(context.Background(), port.SecretKey("d1", secretID, version), []byte(value))
}

func (f *resolving) update(t *testing.T, revision uint64, secretID string, want llmprofile.State) {
	t.Helper()

	key, profileID := refKey(f.profile.Ref), f.profile.ID

	view, err := f.svc.Update(t.Context(), testProject, key, profileID, revision, secretID)
	if err != nil || view.State != want {
		t.Fatalf("Update() = %+v, %v, want the state %s", view, err, want)
	}
}

type answer struct {
	Resolved

	err error
}

func (f *resolving) resolve(ctx context.Context) answer {
	got, err := f.svc.Resolve(ctx, testProject, f.profile.Ref)

	return answer{got, err}
}

// start resolves on a goroutine, and returns once everything waits.
func (f *resolving) start(ctx context.Context) <-chan answer {
	answers := make(chan answer, 1)

	go func() { answers <- f.resolve(ctx) }()

	synctest.Wait()

	return answers
}

// want expects this secret in the answer, after so many reads in all.
func (f *resolving) want(
	t *testing.T, got answer, secretID string, version uint64, reads int64,
) {
	t.Helper()
	wantErr(t, "Resolve", got.err, nil)

	if got.SecretID != secretID || got.SecretVersion != version || f.reads.Load() != reads ||
		string(got.Value()) != fmt.Sprint(valuePrefix, secretID, version) {
		t.Fatalf("%+v after %d reads, want version %d of %s after %d",
			got, f.reads.Load(), version, secretID, reads)
	}
}

func TestCallersShareOneLoad(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fix, ctx := newResolving(t), t.Context()
		leaving, cancel := context.WithCancel(ctx)
		open := fix.hold()
		starter, joiner, stays := fix.start(leaving), fix.start(leaving), fix.start(ctx)

		cancel()
		wantErr(t, "starter", (<-starter).err, context.Canceled)
		wantErr(t, "joiner", (<-joiner).err, context.Canceled)
		time.Sleep(failurePause) // Forgetting failures leaves a running load alone.

		late := fix.start(ctx)

		open()
		fix.want(t, <-stays, fix.first, 1, 1)
		fix.want(t, <-late, fix.first, 1, 1)

		// If every caller leaves, the load still fills memory.
		fix.update(t, 1, fix.second, llmprofile.StateNotLoaded)

		leaving, cancel = context.WithCancel(ctx)
		open, starter = fix.hold(), fix.start(leaving)

		cancel()
		wantErr(t, "only caller", (<-starter).err, context.Canceled)
		open()
		synctest.Wait()
		fix.want(t, fix.resolve(ctx), fix.second, 1, 2)
	})
}

func TestChangesCountFromTheNextRequest(t *testing.T) {
	t.Parallel()

	fix, ctx := newResolving(t), t.Context()
	before := fix.resolve(ctx)
	fix.want(t, before, fix.first, 1, 1)
	fix.update(t, 1, fix.second, llmprofile.StateNotLoaded)
	fix.want(t, fix.resolve(ctx), fix.second, 1, 2)
	fix.update(t, 2, fix.first, llmprofile.StateReady)

	fix.set(fix.first, 2, secret.Ready)
	fix.update(t, 3, fix.first, llmprofile.StateNotLoaded)
	fix.want(t, fix.resolve(ctx), fix.first, 2, 3)

	fix.Fail(port.ErrSecretStoreLocked)
	fix.want(t, fix.resolve(ctx), fix.first, 2, 3)
	fix.want(t, before, fix.first, 1, 3)

	if view := mustCreate(t, fix.svc, altProfile, fix.first); view.State != llmprofile.StateReady {
		t.Errorf("Create() = %+v, want ready", view)
	}

	fix.set(fix.first, 3, secret.Ready)
	wantErr(t, "Resolve(locked)", fix.resolve(ctx).err, port.ErrSecretStoreLocked)

	if fix.svc.memory.has(loadKey{fix.first, 1}) {
		t.Error("an outdated version stays in memory")
	}

	fix.profile.Ref.Name = "unknown"
	wantErr(t, "Resolve(unknown)", fix.resolve(ctx).err, llmprofile.ErrNotFound)
}

func TestOlderLoadKeepsNewerVersion(t *testing.T) {
	t.Parallel()

	var older, newer secrets.Grant

	older.Version, newer.Version = 1, 2
	memory, key := newCache(), loadKey{"", 1}
	running := &load{make(chan struct{}), older, nil, time.Time{}}
	memory.loads[key], memory.grants[""] = running, newer
	memory.run(t.Context(), key, running,
		func(context.Context) (secrets.Grant, error) { return older, nil })

	if !memory.has(loadKey{"", 2}) {
		t.Error("the load of version 1 replaced version 2")
	}
}

func TestDropDuringLoad(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fix := newResolving(t)
		open := fix.hold()
		waiting := fix.start(t.Context())

		fix.set(fix.first, 1, secret.Deleted)
		wantErr(t, "deleted", fix.resolve(t.Context()).err, llmprofile.ErrSecretDeleted)
		open()
		fix.want(t, <-waiting, fix.first, 1, 1)

		if fix.svc.memory.has(loadKey{fix.first, 1}) {
			t.Error("the dropped secret is in memory")
		}
	})
}

// wantFailure expects the locked store's error, after so many reads and audit
// records in all, and one failure in memory.
func (f *resolving) wantFailure(t *testing.T, tries int64) {
	t.Helper()
	wantErr(t, "Resolve(locked)", f.resolve(t.Context()).err, port.ErrSecretStoreLocked)

	if f.reads.Load() != tries || f.audits.Load() != tries || len(f.svc.memory.loads) != 1 {
		t.Fatalf("%d reads, %d audit records, and %d failures, want %d, %d, and 1",
			f.reads.Load(), f.audits.Load(), len(f.svc.memory.loads), tries, tries)
	}
}

func TestFailedLoadPauses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fix := newResolving(t)
		fix.Fail(port.ErrSecretStoreLocked)
		fix.wantFailure(t, 1)
		time.Sleep(failurePause - time.Nanosecond)
		fix.wantFailure(t, 1)
		time.Sleep(time.Nanosecond)
		fix.wantFailure(t, 2)

		// A new version is tried at once, and so is a secret that was dropped.
		fix.set(fix.first, 2, secret.Ready)
		fix.wantFailure(t, 3)
		fix.svc.EvictSecret(fix.first)
		fix.wantFailure(t, 4)

		// Another secret loads during the pause. Its request also clears an old failure.
		fix.update(t, 1, fix.second, llmprofile.StateNotLoaded)
		fix.Fail(nil)
		fix.want(t, fix.resolve(t.Context()), fix.second, 1, 5)
		time.Sleep(failurePause)
		fix.want(t, fix.resolve(t.Context()), fix.second, 1, 5)

		if len(fix.svc.memory.loads) != 0 {
			t.Error("a failure stays in memory after its pause")
		}
	})
}

// Only an error that answers until the pause is over has the mark.
func TestPausedErrorsAreMarked(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fix := newResolving(t)
		check := func(err, want error, marked bool) {
			t.Helper()
			wantErr(t, "Resolve", err, want)

			if errors.Is(err, ErrLoadPaused) != marked {
				t.Errorf("the mark on %v isn't %t", err, marked)
			}
		}

		fix.store.readErr = errDatabase
		check(fix.resolve(t.Context()).err, errDatabase, false)

		fix.store.readErr = nil
		leaving, cancel := context.WithCancel(t.Context())
		open := fix.hold()
		left, dropped := fix.start(leaving), fix.start(t.Context())

		cancel()
		check((<-left).err, context.Canceled, false)
		fix.Fail(port.ErrSecretStoreLocked)
		fix.svc.EvictSecret(fix.first)
		open()
		check((<-dropped).err, port.ErrSecretStoreLocked, false)

		fix.Fail(port.ErrSecretNotFound)

		for range 2 { // From the load, and from memory.
			check(fix.resolve(t.Context()).err, llmprofile.ErrSecretMissing, true)
		}
	})
}

// The first request after the database or the audit log is back works.
func TestDatabaseFailuresDontPause(t *testing.T) {
	t.Parallel()

	fix := newResolving(t)
	for want, failing := range map[error]*error{
		port.ErrDatabaseUnavailable: &fix.store.secretErr,
		secrets.ErrAuditUnavailable: &fix.auditErr,
	} {
		*failing = errDatabase
		err := fix.resolve(t.Context()).err
		wantErr(t, "Resolve", err, want)

		*failing = nil

		wantErr(t, "Resolve(after it)", fix.resolve(t.Context()).err, nil)

		if errors.Is(err, ErrLoadPaused) {
			t.Errorf("%v has a pause", err)
		}

		fix.svc.EvictSecret(fix.first)
	}
}

func TestResolveErrors(t *testing.T) {
	t.Parallel()

	// What happens once the first read of the profile is over.
	for want, onGrant := range map[error]func(*resolving){
		llmprofile.ErrSecretDeleted: func(f *resolving) { f.set(f.first, 1, secret.Deleted) },
		llmprofile.ErrSecretNeedsRotation: func(f *resolving) {
			f.set(f.first, 1, secret.NeedsRotation)
		},
		port.ErrSecretStoreUnavailable: func(f *resolving) { time.AfterFunc(2*loadLimit, f.hold()) },
		secret.ErrNotFound: func(f *resolving) { // The profile has another secret by now.
			f.set(f.first, 1, secret.Deleted)
			_ = f.store.UpdateLLMProfileSecret(context.Background(), f.profile.ID, 1, f.second)
		},
		llmprofile.ErrSecretMissing: func(f *resolving) { f.Fail(port.ErrSecretNotFound) },
		port.ErrSecretStoreLocked:   func(f *resolving) { f.Fail(port.ErrSecretStoreLocked) },
		safego.ErrPanic:             func(*resolving) { panic(valuePrefix) },
	} {
		t.Run(want.Error(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				fix := newResolving(t)
				fix.onGrant = func() { onGrant(fix) }

				err := fix.resolve(t.Context()).err
				wantErr(t, "Resolve", err, want)
				synctest.Wait()
				wantNoValue(t, err, fix.svc)
				time.Sleep(2 * loadLimit) // A read that nobody waits for has to end too.
			})
		})
	}
}

func wantNoValue(t *testing.T, items ...any) {
	t.Helper()

	asBytes := strings.Trim(fmt.Sprintf("%d", []byte(valuePrefix)), "[]") // As fmt prints a []byte.

	for _, item := range items {
		text := fmt.Sprintf("%+v %#v", item, item)
		if strings.Contains(text, valuePrefix) || strings.Contains(text, asBytes) {
			t.Errorf("the text of a %T holds the value", item)
		}
	}
}

func TestValueStaysPrivate(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fix := newResolving(t)
		got := fix.resolve(t.Context())

		synctest.Wait()
		wantNoValue(t, got.Resolved, fix.svc, fix.svc.memory)
		clear(got.Value())
		fix.want(t, got, fix.first, 1, 1)
	})
}
