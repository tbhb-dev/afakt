// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmprofiles //nolint:testpackage // Dropping a secret from memory has no exported caller yet.

import (
	"context"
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

const (
	deployment  = "d1"
	valuePrefix = "made-up-"
)

// valueStore counts the reads, and holds each one until the gate opens.
type valueStore struct {
	*secretstoretest.Fake

	reads atomic.Int32
	gate  chan struct{}
}

func (v *valueStore) Get(ctx context.Context, key string) ([]byte, error) {
	v.reads.Add(1)
	<-v.gate

	return v.Fake.Get(ctx, key) //nolint:wrapcheck // The fake's own error.
}

// hold makes the next reads wait until the returned function runs.
func (v *valueStore) hold() func() {
	gate := make(chan struct{})
	v.gate = gate

	return func() { close(gate) }
}

// server stands in for the audit log and the server's lock. Each grant calls
// onGrant before it reads the secret's record.
type server struct {
	port.SecretAuditLog
	port.ServerLock

	auditErr error
	onGrant  func()
}

func (s *server) AppendSecretAudit(context.Context, secret.AuditEntry) error { return s.auditErr }

func (s *server) Held(context.Context) error {
	s.onGrant()

	return nil
}

type resolveFixture struct {
	*Service

	store         *memoryStore
	values        *valueStore
	server        *server
	profile       llmprofile.Profile
	first, second string
}

// newResolveFixture has the profile claude-code:primary with the first secret.
func newResolveFixture(t *testing.T) *resolveFixture {
	t.Helper()

	store, _, first, second := newFixture(t)
	values := &valueStore{secretstoretest.NewFake(0), atomic.Int32{}, nil}
	values.hold()()

	srv := &server{nil, nil, nil, func() {}}
	granter := secrets.New(store, values, srv, srv, slog.New(slog.DiscardHandler), deployment)
	svc := New(store, store, granter)
	view := mustCreate(t, svc, primaryProfile, first)
	fix := &resolveFixture{svc, store, values, srv, view.Record.Profile, first, second}

	fix.put(t, first, 1)
	fix.put(t, second, 1)

	return fix
}

func valueOf(secretID string, version uint64) string {
	return fmt.Sprintf("%s%s-%d", valuePrefix, secretID, version)
}

// put stores a version of the secret and points its record there.
func (f *resolveFixture) put(t *testing.T, secretID string, version uint64) {
	t.Helper()

	key := port.SecretKey(deployment, secretID, version)
	wantErr(t, "Put", f.values.Put(t.Context(), key, []byte(valueOf(secretID, version))), nil)

	f.setVersion(secretID, version)
}

func (f *resolveFixture) setVersion(secretID string, version uint64) {
	record := f.store.secrets[secretID]
	record.Version = version
	f.store.secrets[secretID] = record
}

func (f *resolveFixture) setState(secretID string, state secret.State) {
	record := f.store.secrets[secretID]
	record.State = state
	f.store.secrets[secretID] = record
}

func (f *resolveFixture) resolve(ctx context.Context) (Resolved, error) {
	return f.Resolve(ctx, testProject, f.profile.Ref)
}

// want resolves the profile and expects this secret after so many reads in all.
func (f *resolveFixture) want(t *testing.T, secretID string, version uint64, reads int32) Resolved {
	t.Helper()

	got, err := f.resolve(t.Context())
	wantErr(t, "Resolve", err, nil)
	wantResolved(t, got, secretID, version)

	if count := f.values.reads.Load(); count != reads {
		t.Errorf("the store had %d reads, want %d", count, reads)
	}

	return got
}

func wantResolved(t *testing.T, got Resolved, secretID string, version uint64) {
	t.Helper()

	if got.value == nil || got.SecretID != secretID || got.SecretVersion != version ||
		string(got.Value()) != valueOf(secretID, version) {
		t.Fatalf("Resolved = %+v, want version %d of %s with its value", got, version, secretID)
	}
}

type answer struct {
	Resolved

	err error
}

// start resolves on a goroutine, and returns once everything waits.
func (f *resolveFixture) start(ctx context.Context) <-chan answer {
	answers := make(chan answer, 1)

	go func() {
		got, err := f.resolve(ctx)
		answers <- answer{got, err}
	}()

	synctest.Wait()

	return answers
}

func TestCallersShareOneLoad(t *testing.T) {
	t.Parallel()

	// Which of the three callers leave during the load. The first one started it.
	for name, leaves := range map[string][3]bool{
		"nobody":   {},
		"starter":  {true, false, false},
		"joiner":   {false, true, false},
		"everyone": {true, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { checkSharedLoad(t, leaves) })
		})
	}
}

func checkSharedLoad(t *testing.T, leaves [3]bool) {
	t.Helper()

	fix := newResolveFixture(t)
	open := fix.values.hold()

	var (
		answers [3]<-chan answer
		cancels [3]context.CancelFunc
	)

	for caller := range leaves {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		answers[caller], cancels[caller] = fix.start(ctx), cancel
	}

	for caller, leave := range leaves {
		if leave {
			cancels[caller]()
			wantErr(t, "left", (<-answers[caller]).err, context.Canceled)
		}
	}

	open()

	for caller, leave := range leaves {
		if !leave {
			wantResolved(t, (<-answers[caller]).Resolved, fix.first, 1)
		}
	}

	synctest.Wait()
	fix.want(t, fix.first, 1, 1)
}

func TestChangesCountFromTheNextRequest(t *testing.T) {
	t.Parallel()

	fix := newResolveFixture(t)
	before := fix.want(t, fix.first, 1, 1)

	update := func(revision uint64, secretID string, want llmprofile.State) {
		t.Helper()

		view, err := fix.Update(
			t.Context(), testProject, refKey(fix.profile.Ref), fix.profile.ID, revision, secretID,
		)
		if err != nil || view.State != want {
			t.Fatalf("Update() = %+v, %v, want the state %s", view, err, want)
		}
	}

	update(1, fix.second, llmprofile.StateNotLoaded)
	fix.want(t, fix.second, 1, 2)
	update(2, fix.first, llmprofile.StateReady)

	fix.put(t, fix.first, 2)
	update(3, fix.first, llmprofile.StateNotLoaded)
	fix.want(t, fix.first, 2, 3)

	fix.values.Fail(port.ErrSecretStoreLocked)
	fix.want(t, fix.first, 2, 3)
	wantResolved(t, before, fix.first, 1)

	if created := mustCreate(t, fix.Service, altProfile, fix.first); created.State !=
		llmprofile.StateReady {
		t.Errorf("Create() = %+v, want ready", created)
	}

	// Memory has only the newest version of each secret.
	if got := fix.memory.grants[fix.first].Version; len(fix.memory.grants) != 2 || got != 2 {
		t.Errorf("memory has version %d of %d secrets", got, len(fix.memory.grants))
	}

	fix.setVersion(fix.first, 3)

	_, err := fix.resolve(t.Context())
	wantErr(t, "Resolve(locked)", err, port.ErrSecretStoreLocked)

	if fix.memory.has(loadKey{fix.first, 1}) {
		t.Error("an outdated version stays in memory")
	}
}

func TestOlderLoadKeepsNewerVersion(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		memory, open := newCache(), make(chan struct{})
		get := func(version uint64, wait <-chan struct{}) {
			_, err := memory.get(t.Context(), loadKey{"secret", version},
				func(context.Context) (secrets.Grant, error) {
					<-wait

					var grant secrets.Grant

					grant.Version = version

					return grant, nil
				})
			wantErr(t, "get", err, nil)
		}

		go get(1, open)

		synctest.Wait()

		ready := make(chan struct{})
		close(ready)
		get(2, ready)
		close(open)
		synctest.Wait()

		if !memory.has(loadKey{"secret", 2}) {
			t.Error("the load of version 1 replaced version 2")
		}
	})
}

func TestDropDuringLoad(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fix := newResolveFixture(t)
		open := fix.values.hold()
		waiting := fix.start(t.Context())

		fix.setState(fix.first, secret.Deleted)

		_, err := fix.resolve(t.Context())
		wantErr(t, "Resolve(deleted)", err, llmprofile.ErrSecretDeleted)
		open()
		wantResolved(t, (<-waiting).Resolved, fix.first, 1)

		if len(fix.memory.grants)+len(fix.memory.loads) != 0 {
			t.Error("the dropped secret is in memory")
		}
	})
}

// failure is what goes wrong around a load, and the error that the caller gets.
type failure struct {
	name    string
	prepare func(fix *resolveFixture)
	want    error
}

func failuresBeforeGrant() []failure {
	return []failure{
		{"unknown profile", func(fix *resolveFixture) {
			clear(fix.store.profiles)
		}, llmprofile.ErrNotFound},
		{"needs rotation", func(fix *resolveFixture) {
			fix.setState(fix.first, secret.NeedsRotation)
		}, llmprofile.ErrSecretNeedsRotation},
		{"deleted meanwhile", func(fix *resolveFixture) {
			fix.server.onGrant = func() { fix.setState(fix.first, secret.Deleted) }
		}, llmprofile.ErrSecretDeleted},
		{"refused meanwhile", func(fix *resolveFixture) {
			fix.server.onGrant = func() { fix.setState(fix.first, secret.NeedsRotation) }
		}, llmprofile.ErrSecretNeedsRotation},
		{"profile changed meanwhile", func(fix *resolveFixture) {
			fix.server.onGrant = func() {
				fix.setState(fix.first, secret.Deleted)

				profile := fix.profile
				profile.SecretID = fix.second
				fix.store.profiles[profile.ID] = profile
			}
		}, secret.ErrNotFound},
	}
}

func failuresOfGrant() []failure {
	return []failure{
		{"no value", func(fix *resolveFixture) {
			fix.values.Fail(port.ErrSecretNotFound)
		}, llmprofile.ErrSecretMissing},
		{"store locked", func(fix *resolveFixture) {
			fix.values.Fail(port.ErrSecretStoreLocked)
		}, port.ErrSecretStoreLocked},
		{"no audit log", func(fix *resolveFixture) {
			fix.server.auditErr = context.DeadlineExceeded
		}, secrets.ErrAuditUnavailable},
		{"panic", func(fix *resolveFixture) {
			fix.server.onGrant = func() { panic(valuePrefix) }
		}, safego.ErrPanic},
		{"no answer in time", func(fix *resolveFixture) {
			time.AfterFunc(loadLimit+time.Second, fix.values.hold())
		}, port.ErrSecretStoreUnavailable},
	}
}

func TestResolveErrors(t *testing.T) {
	t.Parallel()

	for _, row := range append(failuresBeforeGrant(), failuresOfGrant()...) {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				fix := newResolveFixture(t)
				row.prepare(fix)

				_, err := fix.resolve(t.Context())
				wantErr(t, "Resolve", err, row.want)
				synctest.Wait()
				wantNoValue(t, err, fix.Service)

				if len(fix.memory.grants)+len(fix.memory.loads) != 0 {
					t.Error("a failed load left something in memory")
				}

				time.Sleep(loadLimit) // A read that nobody waits for has to end too.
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
		fix := newResolveFixture(t)
		got := fix.want(t, fix.first, 1, 1)

		synctest.Wait()
		wantNoValue(t, got, &got, fix.Service, fix.memory, fix.memory.grants)

		clear(got.Value())
		wantResolved(t, got, fix.first, 1)
		fix.want(t, fix.first, 1, 1)
	})
}
