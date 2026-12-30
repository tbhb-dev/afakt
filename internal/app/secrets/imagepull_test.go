// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// imageValues notes each read of a value, with the number of audit entries by then.
type imageValues struct {
	*secretstoretest.Fake

	database *database
	reads    map[string]int
}

func (v imageValues) Get(ctx context.Context, key string) ([]byte, error) {
	v.reads[key] = len(v.database.entries)

	return v.Fake.Get(ctx, key)
}

// newImageFixture stores these records, each with a value that ends with its ID.
func newImageFixture(records ...secret.Secret) (fixture, imageValues) {
	fix := newFixture()
	values := imageValues{fix.values, fix.database, map[string]int{}}
	fix.service = secrets.New(fix.database, values, fix.database, fix.lock,
		slog.New(slog.NewTextHandler(fix.output, nil)), "d1")

	for _, record := range records {
		fix.database.records[record.ID] = record
		_, _ = fix.values.Put(
			context.Background(),
			keyOf(record),
			item(record.Type, madeUpValue+record.ID),
		)
	}

	return fix, values
}

func keyOf(record secret.Secret) string { return secret.Key("d1", record.ID, record.Version) }

func imageToken(id string, created int64) secret.Secret {
	var record secret.Secret

	record.ID, record.ProjectID, record.Version = id, "p1", 1
	record.Type, record.State = secret.GitHubPackagesToken, secret.Ready
	record.CreatedAt = time.Unix(created, 0)

	return record
}

// counted says whether a pull for p1 considers the record at now.
func counted(record secret.Secret, now time.Time) bool {
	expired := record.Expiry == secret.ExpiryExact && !now.Before(record.ExpiresAt)

	return record.ProjectID == "p1" && record.Type == secret.GitHubPackagesToken &&
		record.State != secret.Deleted && record.State != secret.Unchecked && !expired
}

// drawRecord draws a record relative to the bubble's clock.
func drawRecord(run *rapid.T, id string, now time.Time) secret.Secret {
	record := imageToken(id, rapid.Int64Range(1, 2).Draw(run, "created"))

	switch rapid.IntRange(0, 6).Draw(run, "difference") {
	case 0:
		record.ProjectID = "p2"
	case 1:
		record.Type = rapid.SampledFrom(secret.Types()).Draw(run, "type")
	case 2:
		record.State = rapid.SampledFrom([]secret.State{
			secret.Unchecked, secret.NeedsRotation, secret.Missing, secret.Deleted,
		}).Draw(run, "state")
	case 3, 4:
		record.Expiry = rapid.SampledFrom([]secret.Expiry{
			secret.ExpiryExact, secret.ExpiryEstimated, secret.ExpiryUnknown, secret.ExpiryNone,
		}).Draw(run, "expiry")
		off := time.Duration(rapid.IntRange(-1, 1).Draw(run, "off")) * time.Second
		record.ExpiresAt = now.Add(off)

		if rapid.Bool().Draw(run, "broken") {
			bad := []secret.State{secret.NeedsRotation, secret.Missing}
			record.State = rapid.SampledFrom(bad).Draw(run, "bad")
		}
	}

	return record
}

func newestCounted(records []secret.Secret, now time.Time) (secret.Secret, bool) {
	var chosen secret.Secret

	found := false

	for _, rec := range records {
		newer := rec.CreatedAt.After(chosen.CreatedAt) ||
			rec.CreatedAt.Equal(chosen.CreatedAt) && rec.ID > chosen.ID
		if counted(rec, now) && (!found || newer) {
			chosen, found = rec, true
		}
	}

	return chosen, found
}

// Whatever a project has, a pull ignores deleted, unchecked and exactly expired
// packages tokens, and decides by the newest of the rest. The audit entry comes first.
func TestGrantImagePull(t *testing.T) {
	t.Parallel()

	now := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

	rapid.Check(t, func(run *rapid.T) {
		records := []secret.Secret{
			drawRecord(run, "a", now), drawRecord(run, "b", now), drawRecord(run, "c", now),
		}

		var (
			fix    fixture
			values imageValues
			grant  secrets.Grant
			err    error
		)

		// rapid calls t.Deadline, so the bubble wraps only the service call.
		synctest.Test(t, func(t *testing.T) {
			fix, values = newImageFixture(records...)
			grant, err = fix.service.GrantImagePull(t.Context(), "p1")
		})

		chosen, found := newestCounted(records, now)

		if found && chosen.State == secret.Ready {
			if err != nil || grant.SecretID != chosen.ID ||
				string(grant.Value()) != madeUpValue+chosen.ID {
				run.Fatalf("grant of %s: %v, want %s", grant.SecretID, err, chosen.ID)
			}

			checkPull(run, values, grant, chosen)
		} else if !errors.Is(err, workload.ErrNoImageToken) || grant.ID != "" ||
			len(fix.database.entries)+len(values.reads) != 0 {
			run.Fatalf("chosen %+v: err %v, entries %v", chosen, err, fix.database.entries)
		}
	})
}

// checkPull expects a grant of got, with its audit entry before the read.
func checkPull(run *rapid.T, values imageValues, grant secrets.Grant, got secret.Secret) {
	var want secret.AuditEntry

	want.Event, want.SecretID, want.Version = secret.Granted, got.ID, got.Version
	want.GrantID, want.Part, want.Purpose = grant.ID, secret.ImageRegistry, secret.ImagePull

	if !slices.Equal(values.database.entries, []secret.AuditEntry{want}) ||
		len(values.reads) != 1 || values.reads[keyOf(got)] != 1 {
		run.Fatalf("entries %+v, want %+v, reads %v", values.database.entries, want, values.reads)
	}
}

type rawListStore struct{ *database }

func (s rawListStore) ListSecrets(context.Context) ([]secret.Secret, error) {
	return slices.Collect(maps.Values(s.records)), nil
}

// TestGrantImagePullExpiry checks expiry and newer broken tokens on the virtual clock.
func TestGrantImagePullExpiry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		now, ready, exact := time.Now(), secret.Ready, secret.ExpiryExact
		est, unk := secret.ExpiryEstimated, secret.ExpiryUnknown
		tok := func(
			id string, at int64, st secret.State, ex secret.Expiry, d time.Duration,
		) secret.Secret {
			rec := imageToken(id, at)
			rec.State, rec.Expiry, rec.ExpiresAt = st, ex, now.Add(d)

			return rec
		}

		const priorID = "prior"

		prior := imageToken(priorID, 1)
		valid := tok(priorID, 1, ready, exact, time.Hour)
		check := func(name, want string, recs ...secret.Secret) {
			fix, values := newImageFixture(recs...)
			log := slog.New(slog.NewTextHandler(fix.output, nil))
			svc := secrets.New(
				rawListStore{fix.database}, values, fix.database, fix.lock, log, "d1",
			)
			grant, err := svc.GrantImagePull(t.Context(), "p1")

			if want == "" && (!errors.Is(err, workload.ErrNoImageToken) ||
				len(fix.database.entries)+len(values.reads) != 0) {
				t.Errorf("%s: (%q, %v) entries %+v reads %v",
					name, grant.SecretID, err, fix.database.entries, values.reads)
			} else if want != "" && (err != nil || grant.SecretID != want) {
				t.Errorf("%s: got (%q, %v), want %q", name, grant.SecretID, err, want)
			}
		}

		check("newest expired", priorID, valid, tok("new", 2, ready, exact, -time.Second))
		check("only expired", "",
			tok(priorID, 1, ready, exact, -time.Hour), tok("new", 2, ready, exact, -time.Second))
		check("needs rotation", "", prior, tok("new", 2, secret.NeedsRotation, exact, time.Hour))
		check("newest missing", "", prior, tok("new", 2, secret.Missing, unk, 0))
		check("estimated past", "est", tok("est", 1, ready, est, -time.Hour))
		check("exact at now", priorID, valid, tok("eq", 2, ready, exact, 0))
		check("only exact now", "", tok("eq", 1, ready, exact, 0))
		check("deleted in list", priorID, prior, tok("del", 2, secret.Deleted, unk, 0))
	})
}

// A failure gives no value, and never the older token.
func TestGrantImagePullFails(t *testing.T) {
	t.Parallel()

	older, newer := imageToken("b", 1), imageToken("a", 2)
	store := func(err error) func(fixture) { return func(fix fixture) { fix.values.Fail(err) } }

	for name, test := range map[string]struct {
		breaks         func(fixture)
		want           error
		entries, reads int
	}{
		"nothing": {func(fixture) {}, nil, 1, 1},
		"no item": {
			func(fix fixture) { _ = fix.values.Delete(context.Background(), keyOf(newer)) },
			workload.ErrNoImageToken, 1, 1,
		},
		"locked": {store(secret.ErrSecretStoreLocked), secret.ErrSecretStoreLocked, 1, 1},
		"denied": {store(secret.ErrSecretStoreDenied), secret.ErrSecretStoreDenied, 1, 1},
		"unavailable": {
			store(secret.ErrSecretStoreUnavailable), secret.ErrSecretStoreUnavailable, 1, 1,
		},
		"unanswered": {
			store(secret.ErrSecretStoreUnanswered), secret.ErrSecretStoreUnanswered, 1, 1,
		},
		"no audit log": {
			func(fix fixture) { fix.database.logErr = errDown },
			secrets.ErrAuditUnavailable, 0, 0,
		},
		"no records": {func(fix fixture) { fix.database.listErr = errDown }, errDown, 0, 0},
		"no lock": {
			func(fix fixture) { fix.lock.err = ownership.ErrServerLockLost },
			ownership.ErrServerLockLost, 0, 0,
		},
		"late lock": { // The lock goes while a person answers the prompt.
			func(fix fixture) { fix.lock.after = 1 }, ownership.ErrServerLockLost, 1, 1,
		},
	} {
		fix, values := newImageFixture(older, newer)
		test.breaks(fix)

		grant, err := fix.service.GrantImagePull(t.Context(), "p1")
		if !errors.Is(err, test.want) || (grant.ID == "") != (test.want != nil) ||
			errors.Is(err, workload.ErrNoImageToken) != (name == "no item") {
			t.Errorf("%s: grant %v, %v, want %v", name, grant, err, test.want)
		}

		_, fellBack := values.reads[keyOf(older)]
		if fellBack || len(values.reads) != test.reads ||
			len(fix.database.entries) != test.entries {
			t.Errorf("%s: reads %v, entries %+v", name, values.reads, fix.database.entries)
		}

		if strings.Contains(fmt.Sprint(fix.output, grant, err), madeUpValue) {
			t.Errorf("%s: the log, the grant or the error shows the value", name)
		}
	}
}

// The error of a store can quote a value. The pull passes it on to its caller, which keeps it
// out of the answer, and logs none of it.
func TestPullStoreErrorStaysOutOfLog(t *testing.T) {
	t.Parallel()

	token := imageToken("a", 1)
	fix, _ := newImageFixture(token)
	value := madeUpValue + token.ID
	encoded := base64.StdEncoding.EncodeToString([]byte(value))
	quoting := fmt.Errorf("%s %s from the vendor: %w", value, encoded, errors.ErrUnsupported)
	fix.values.Fail(quoting)

	fake := &pulls{fix, nil, nil, nil, nil, func() {}}

	digest, err := fake.pull(t.Context())
	if digest != "" || !errors.Is(err, errors.ErrUnsupported) || fake.steps != nil ||
		strings.Contains(fix.output.String(), madeUpValue) ||
		strings.Contains(fix.output.String(), encoded) {
		t.Errorf("%q, %v, %q, log %s", digest, err, fake.steps, fix.output)
	}
}

// pulls notes what a pull does, in order. It stands for the cache and the images.
type pulls struct {
	fixture

	steps                      []string
	useErr, fetchErr, cleanErr error
	during                     func()
}

const signedDigest = "signed"

func (p *pulls) Use(_ context.Context, dir string) (func(), error) {
	p.note("use " + dir)

	return func() { p.note("release") }, p.useErr
}

func (p *pulls) Clean(dir string) error {
	p.note("clean " + dir)

	return p.cleanErr
}

func (p *pulls) Fetch(
	_ context.Context, token secret.Bytes, cache, reference string,
) (workload.SignedImage, error) {
	p.note(fmt.Sprintf("fetch %s to %s with %s, %s", reference, cache, token, token.Reveal()))
	p.during()

	var image workload.SignedImage

	if p.fetchErr != nil {
		return image, p.fetchErr
	}

	image.Digest, image.Parts = signedDigest, []string{signedDigest}

	return image, nil
}

// Open gives no file, only the folder and the part that it was asked for.
func (p *pulls) Open(cache, part string) (workload.ImagePart, error) {
	return workload.ImagePart{ReadSeekCloser: nil, MediaType: cache + " " + part}, nil
}

func (p *pulls) signed() *secrets.SignedImages { return p.signedFor(p) }

// signedFor returns the pulls of a server that can pull, with these images.
func (p *pulls) signedFor(images secrets.Images) *secrets.SignedImages {
	pull := secrets.Pull{Cache: p, Images: images, Unsupported: nil}

	signed := pull.Signed(p.service, "p1", "CACHE")
	if signed == nil {
		panic("no pulls") // nilaway doesn't know that t.Fatal ends the test.
	}

	return signed
}

func (p *pulls) pull(ctx context.Context) (string, error) {
	return p.signed().Fetch(ctx, "latest")
}

func (p *pulls) note(step string) {
	p.steps = append(p.steps, fmt.Sprintf("%d %s", len(p.database.entries), step))
}

// The audit entry comes before the cache's lock, and the lock lasts until the download is over.
// The end of the caller wins over a failure, but not over a digest. Only a pull that worked
// cleans the cache, after the lock and before it returns, and a failed cleanup only warns.
func TestPullRoute(t *testing.T) {
	t.Parallel()

	refused := &workload.ImageError{Kind: workload.ErrImageRefused, Reason: ""}
	failed := []string{
		"1 use CACHE", "1 fetch latest to CACHE with [secret], " + madeUpValue + "a", "1 release",
	}
	all := append(slices.Clone(failed), "1 clean CACHE")

	for name, test := range map[string]struct {
		ends                             bool
		useErr, fetchErr, cleanErr, want error
		steps                            []string
	}{
		"works":         {false, nil, nil, nil, nil, all},
		"ends late":     {true, nil, nil, nil, nil, all},
		"cleanup fails": {false, nil, nil, errDown, nil, all},
		"fails":         {false, nil, refused, nil, refused, failed},
		"ends":          {true, nil, refused, nil, context.Canceled, failed},
		"no cache":      {false, refused, nil, nil, refused, failed[:1]},
	} {
		fix, _ := newImageFixture(imageToken("a", 1))
		ctx, cancel := context.WithCancel(t.Context())
		fake := &pulls{fix, nil, test.useErr, test.fetchErr, test.cleanErr, func() {
			if test.ends {
				cancel()
			}
		}}

		digest, err := fake.pull(ctx)

		cancel()

		if (digest == signedDigest) != (test.want == nil) || !errors.Is(err, test.want) ||
			!slices.Equal(fake.steps, test.steps) {
			t.Errorf("%s: %q, %v, %q", name, digest, err, fake.steps)
		}

		warned := strings.Contains(fix.output.String(), "image cache not cleaned")
		if warned != (test.cleanErr != nil) {
			t.Errorf("%s: warned %t: %s", name, warned, fix.output)
		}
	}
}

// Each request on the same route has an audit entry of its own, and it's there before the lock.
func TestPullRouteAgain(t *testing.T) {
	t.Parallel()

	fix, _ := newImageFixture(imageToken("a", 1))
	fake := &pulls{fix, nil, nil, nil, nil, func() {}}
	route := fake.signed()

	_, first := route.Fetch(t.Context(), "latest")
	_, second := route.Fetch(t.Context(), "latest")

	entries := make([]string, len(fake.steps))
	for i, step := range fake.steps {
		entries[i], _, _ = strings.Cut(step, " ")
	}

	if errors.Join(first, second) != nil ||
		!slices.Equal(entries, []string{"1", "1", "1", "1", "2", "2", "2", "2"}) {
		t.Errorf("%v, %v, %q", first, second, fake.steps)
	}
}

func TestPullRouteRefuses(t *testing.T) {
	t.Parallel()

	fix, _ := newImageFixture()
	fake := &pulls{fix, nil, nil, nil, nil, func() {}}

	digest, err := fake.pull(t.Context())
	if digest != "" || !errors.Is(err, workload.ErrNoImageToken) || fake.steps != nil {
		t.Errorf("no token: %q, %v, %q", digest, err, fake.steps)
	}

	var here secrets.Pull

	elsewhere := here
	elsewhere.Unsupported = errDown

	if here.Signed(nil, "p1", "") != nil || elsewhere.Signed(nil, "p1", "CACHE") != nil {
		t.Error("pulls without a cache, or without local workloads")
	}
}
