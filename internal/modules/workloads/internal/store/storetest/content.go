// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// contentFixture is one database with a content service over an object store in memory.
type contentFixture struct {
	records  *Server
	database *sql.DB
	key      func(string, string) string
	objects  *objects
	service  *app.ContentService
	// parents has the workload of each start that the fixture added.
	parents map[string]string
}

// connect gives the fixture an object store of its own, and a service over it.
func (fixture *contentFixture) connect() {
	fixture.objects = newObjects()
	deps := depending(fixture.records)
	deps.Content = fixture.objects
	fixture.service = app.NewContentService(deps, defaultProject, time.Now)
}

// Content checks the writes, the references and the sweep of stored content.
func Content(t *testing.T, store *Server, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := newContentFixture(t, store, database, postgres)

	checkInputs(t, fixture)
	checkInterruptions(t, fixture)
	checkReferenceAndExpiry(t, fixture)
	checkNoReferencedContentGoes(t, fixture)
}

func newContentFixture(
	t *testing.T, store *Server, database *sql.DB, postgres bool,
) *contentFixture {
	t.Helper()

	fixture := &contentFixture{
		records: store, database: database, key: databaseKey(t, postgres),
		parents: map[string]string{}, objects: nil, service: nil,
	}
	fixture.connect()

	return fixture
}

type failer interface {
	Helper()
	Fatal(args ...any)
}

func (fixture *contentFixture) upload(
	ctx context.Context,
	data string,
) (workloads.ContentRef, error) {
	ref, err := fixture.service.StoreInput(ctx, int64(len(data)), domain.Digest([]byte(data)),
		strings.NewReader(data))

	return ref, errors.Join(err)
}

// start adds a workload with a waiting start, and returns the start's ID.
func (fixture *contentFixture) start(ctx context.Context, test failer) string {
	test.Helper()

	workloadID := typeid.New("workload", time.Now(), idbytes.New())
	startID := typeid.New("workload_start", time.Now(), idbytes.New())

	err := InsertWorkload(ctx, fixture.database, fixture.key("workload", workloadID),
		fixture.key("project", defaultProject), "", "{}")
	if err == nil {
		err = InsertStart(ctx, fixture.database, fixture.key("workload_start", startID),
			fixture.key("workload", workloadID), startID, `["true"]`)
	}

	if err != nil {
		test.Fatal(err)
	}

	fixture.parents[startID] = workloadID

	return startID
}

// age makes content old enough for the sweep, whatever its state.
func (fixture *contentFixture) age(ctx context.Context, test failer, contentID string) {
	test.Helper()

	const (
		written = `UPDATE workload_content SET
			write_until='2026-01-01T00:00:00.000000Z' WHERE id=$1`
		available = `UPDATE workload_content SET
			available_at='2026-01-01T00:00:00.000000Z' WHERE id=$1 AND available_at IS NOT NULL`
	)

	for _, statement := range []string{written, available} {
		_, err := fixture.database.ExecContext(
			ctx,
			statement,
			fixture.key("workload_content", contentID),
		)
		if err != nil {
			test.Fatal(err)
		}
	}
}

// states counts the records of content in each state.
func (fixture *contentFixture) states(t *testing.T) map[string]int {
	t.Helper()

	rows, err := fixture.database.QueryContext(t.Context(),
		"SELECT state, count(*) FROM workload_content GROUP BY state")
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	states := map[string]int{}

	for rows.Next() {
		var (
			state string
			count int
		)

		must(t, rows.Scan(&state, &count))
		states[state] = count
	}

	must(t, rows.Err())

	return states
}

// empty deletes every reference and record, for a check that counts them.
func (fixture *contentFixture) empty(t *testing.T) {
	t.Helper()

	execute(t, fixture.database, "UPDATE workload_starts SET input_content_id=NULL")
	execute(t, fixture.database, "DELETE FROM workload_output_parts")
	execute(t, fixture.database, "DELETE FROM workload_outputs")
	execute(t, fixture.database, "DELETE FROM workload_content")

	fixture.connect()
}

func checkInputs(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()

	for _, data := range []string{"", "an input"} {
		ref, err := fixture.upload(ctx, data)
		must(t, err)

		if ref.Size != int64(len(data)) || ref.Digest != domain.Digest([]byte(data)) {
			t.Errorf("got the reference %+v for %q", ref, data)
		}

		start := fixture.start(ctx, t)
		must(t, fixture.records.ReferInput(ctx, defaultProject, start, ref.ID))
		must(t, fixture.records.ReferInput(ctx, defaultProject, start, ref.ID))

		fixture.age(ctx, t, ref.ID)
		must(t, fixture.service.Sweep(ctx))

		if got := fixture.states(t)["available"]; got == 0 {
			t.Errorf("the sweep deleted an input that a start refers to")
		}

		other, err := fixture.upload(ctx, data)
		must(t, err)
		wantError(t, fixture.records.ReferInput(ctx, defaultProject, start, other.ID),
			workloads.ErrContentNotAvailable)
	}

	checkNotReferable(t, fixture)
}

// Content that's writing or deleting can't be referred to.
func checkNotReferable(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()
	fixture.empty(t)

	ref, err := fixture.upload(ctx, "gone soon")
	must(t, err)

	start := fixture.start(ctx, t)

	fixture.objects.failing(removes)
	fixture.age(ctx, t, ref.ID)
	wantError(t, fixture.service.Sweep(ctx), errObjects)

	wantError(t, fixture.records.ReferInput(ctx, defaultProject, start, ref.ID),
		workloads.ErrContentNotAvailable)
	wantError(t, fixture.records.CompleteContent(ctx, ref.ID, "1", time.Now()),
		workloads.ErrContentNotAvailable)

	var writing workloads.Content

	writing.ID = typeid.New("workload_content", time.Now(), idbytes.New())
	writing.ProjectID, writing.ObjectName = defaultProject, "writing"
	writing.Kind, writing.Digest = workloads.InputContent, domain.Digest(nil)
	writing.CreatedAt, writing.WriteUntil = time.Now(), time.Now().Add(time.Hour)
	must(t, fixture.records.BeginContent(ctx, writing))

	wantError(t, fixture.records.ReferInput(ctx, defaultProject, start, writing.ID),
		workloads.ErrContentNotAvailable)
	wantError(t, fixture.records.ReferInput(
		ctx,
		defaultProject,
		typeid.New(
			"workload_start",
			time.Now(),
			idbytes.New(),
		),
		ref.ID,
	), workloads.ErrWorkloadNotFound)
	// A writer that's too late can't make its content available.
	wantError(t, fixture.records.CompleteContent(ctx, writing.ID, "2", time.Now().Add(time.Hour)),
		workloads.ErrContentNotAvailable)
}

// Each failure of the object store leaves nothing available, and the next sweep
// goes on from wherever the last one stopped.
func checkInterruptions(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()

	for _, step := range []string{putBefore, putAfter} {
		fixture.empty(t)
		fixture.objects.failing(step)

		_, err := fixture.upload(ctx, "never there")
		wantError(t, err, errObjects)

		if states := fixture.states(t); states["available"] != 0 || states["writing"] != 0 {
			t.Errorf("%s: got the records %v", step, states)
		}

		fixture.objects.failing()
		must(t, fixture.service.Sweep(ctx))

		if fixture.objects.count() != 0 || len(fixture.states(t)) != 0 {
			t.Errorf(
				"%s: %d objects and %v records stay",
				step,
				fixture.objects.count(),
				fixture.states(t),
			)
		}
	}

	checkStoppedSweeps(t, fixture)
}

func checkStoppedSweeps(t *testing.T, fixture *contentFixture) {
	t.Helper()

	const block = `CREATE TABLE content_block
		(id $TYPE REFERENCES workload_content (id))`

	ctx := t.Context()
	fixture.empty(t)

	ref, err := fixture.upload(ctx, "old")
	must(t, err)

	fixture.age(ctx, t, ref.ID)

	// The sweep stops after the mark.
	fixture.objects.failing(removes)
	wantError(t, fixture.service.Sweep(ctx), errObjects)

	if fixture.objects.count() != 1 || fixture.states(t)["deleting"] != 1 {
		t.Errorf(
			"after the mark: %d objects and %v records",
			fixture.objects.count(),
			fixture.states(t),
		)
	}

	// It stops after the object: a row that the sweep doesn't know keeps the record.
	fixture.objects.failing()

	columnType := "TEXT"
	if fixture.key("project", defaultProject) != defaultProject {
		columnType = "uuid"
	}

	execute(t, fixture.database, strings.Replace(block, "$TYPE", columnType, 1))
	_, err = fixture.database.ExecContext(ctx, "INSERT INTO content_block VALUES ($1)",
		fixture.key("workload_content", ref.ID))
	must(t, err)

	err = fixture.service.Sweep(ctx)
	if err == nil {
		t.Error("the sweep deleted a record that a row refers to")
	}

	if fixture.objects.count() != 0 || fixture.states(t)["deleting"] != 1 {
		t.Errorf(
			"after the object: %d objects and %v records",
			fixture.objects.count(),
			fixture.states(t),
		)
	}

	execute(t, fixture.database, "DROP TABLE content_block")
	must(t, fixture.service.Sweep(ctx))

	if len(fixture.states(t)) != 0 {
		t.Errorf("after the record: %v", fixture.states(t))
	}
}

// Of a reference and the expiry of the same content, one wins: the content stays
// whole and referred to, or it's gone and the reference is refused.
func checkReferenceAndExpiry(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()
	fixture.empty(t)

	// The reference comes between the sweep's look and its mark.
	ref, err := fixture.upload(ctx, "late reference")
	must(t, err)

	fixture.age(ctx, t, ref.ID)

	now := time.Now()
	found, err := fixture.records.ExpiredContent(
		ctx,
		now,
		now.Add(-domain.UnreferencedContentAge),
		"",
	)
	must(t, err)

	if len(found) != 1 || found[0] != ref.ID {
		t.Fatalf("got the expired content %v, want %s", found, ref.ID)
	}

	must(t, fixture.records.ReferInput(ctx, defaultProject, fixture.start(ctx, t), ref.ID))
	must(
		t,
		fixture.records.MarkContent(ctx, ref.ID, now, now.Add(-domain.UnreferencedContentAge)),
	)

	if fixture.states(t)["available"] != 1 {
		t.Fatalf("the sweep marked content that a start refers to: %v", fixture.states(t))
	}

	const rounds = 20

	for range rounds {
		raceReferenceAndExpiry(t, fixture)
	}
}

func raceReferenceAndExpiry(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()
	fixture.empty(t)

	ref, err := fixture.upload(ctx, "raced")
	must(t, err)

	start := fixture.start(ctx, t)
	fixture.age(ctx, t, ref.ID)

	var (
		both         sync.WaitGroup
		referred     error
		swept        error
		releaseStart = make(chan struct{})
	)

	both.Go(func() {
		<-releaseStart

		referred = fixture.records.ReferInput(ctx, defaultProject, start, ref.ID)
	})
	both.Go(func() {
		<-releaseStart

		swept = fixture.service.Sweep(ctx)
	})
	close(releaseStart)
	both.Wait()
	must(t, swept)

	states := fixture.states(t)

	switch {
	case referred == nil:
		if states["available"] != 1 || fixture.objects.count() != 1 {
			t.Fatalf("the reference won: %v and %d objects", states, fixture.objects.count())
		}
	case errors.Is(referred, workloads.ErrContentNotAvailable):
		if len(states) != 0 || fixture.objects.count() != 0 {
			t.Fatalf("the expiry won: %v and %d objects", states, fixture.objects.count())
		}
	default:
		t.Fatal(referred)
	}
}

// Over any order of uploads, references, expiry and failures, no object that a
// start refers to disappears.
func checkNoReferencedContentGoes(t *testing.T, fixture *contentFixture) {
	t.Helper()

	fixture.empty(t)
	rapid.Check(t, func(run *rapid.T) {
		var uploads []workloads.ContentRef

		referred := map[string]workloads.ContentRef{}
		ctx := run.Context()
		faults := []string{putBefore, putAfter, getFails, removes}

		const longest = 64

		pick := func() workloads.ContentRef {
			if len(uploads) == 0 {
				run.Skip("nothing uploaded")
			}

			return rapid.SampledFrom(uploads).Draw(run, "content")
		}

		run.Repeat(map[string]func(*rapid.T){
			"upload": func(run *rapid.T) {
				data := rapid.StringN(0, -1, longest).Draw(run, "data")

				ref, err := fixture.upload(ctx, data)
				if err == nil {
					uploads = append(uploads, ref)
				}
			},
			"refer": func(run *rapid.T) {
				ref := pick()
				start := fixture.start(ctx, run)

				if fixture.records.ReferInput(ctx, defaultProject, start, ref.ID) == nil {
					referred[start] = ref
				}
			},
			"expire": func(run *rapid.T) { fixture.age(ctx, run, pick().ID) },
			"fail": func(run *rapid.T) {
				fixture.objects.failing(rapid.SliceOfDistinct(rapid.SampledFrom(faults),
					rapid.ID[string]).Draw(run, "faults")...)
			},
			// A failed sweep is one that a crash stopped partway.
			"sweep": func(*rapid.T) { _ = fixture.service.Sweep(ctx) },
			"": func(run *rapid.T) {
				for start, ref := range referred {
					expect(run, "kept "+start, fixture.intact(ctx, start, ref), nil)
				}
			},
		})
		fixture.objects.failing()
	})
}

// intact reads a start's input as a later reader does: through the record.
func (fixture *contentFixture) intact(
	ctx context.Context,
	start string,
	ref workloads.ContentRef,
) error {
	const query = `SELECT c.object_name, c.object_nuid FROM workload_starts s
		JOIN workload_content c ON c.id=s.input_content_id
		WHERE s.id=$1 AND c.state='available'`

	var name, nuid string

	err := fixture.database.QueryRowContext(ctx, query, fixture.key("workload_start", start)).
		Scan(&name, &nuid)
	if err != nil {
		return errors.Join(err)
	}

	stored, ok := fixture.objects.peek(name)
	if !ok || stored.nuid != nuid ||
		!bytes.Equal([]byte(domain.Digest(stored.data)), []byte(ref.Digest)) {
		return workloads.ErrContentDamaged
	}

	return nil
}
