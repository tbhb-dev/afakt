// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"bytes"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Outputs checks that empty, missing and incomplete output have different
// answers, that an offset exists once, and that parts keep their content.
func Outputs(t *testing.T, store *Server, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := newContentFixture(t, store, database, postgres)
	fixture.empty(t)
	checkStreamStates(t, fixture)
	checkParts(t, fixture)
}

// streamCase is the streams of one instance, as SQL sets them, and what it answers.
type streamCase struct {
	// rows are the values after instance_id of the rows of workload_outputs.
	rows           [][]any
	stdout, stderr workloads.StreamState
	missing        bool
}

func streamCases() []streamCase {
	const (
		sealed       = "2026-12-02T01:00:00.000000Z"
		some, double = 4, 8
	)

	open, complete := workloads.StreamOpen, workloads.StreamComplete
	empty, missing := workloads.StreamEmpty, workloads.StreamMissing
	// The stream, complete_size, expected_size, is_missing and sealed_at.
	row := func(values ...any) []any { return values }

	return []streamCase{
		{nil, open, open, false},
		{[][]any{row("stdout", some, nil, false, nil)}, open, open, false},
		{[][]any{row("stdout", some, double, false, nil)}, open, open, false},
		{[][]any{
			row("stdout", some, some, false, sealed), row("stderr", 0, 0, false, sealed),
		}, complete, empty, false},
		{[][]any{row("stdout", some, double, false, sealed)}, missing, open, true},
		{[][]any{row("stderr", 0, nil, true, nil)}, open, missing, true},
		{[][]any{row("stderr", some, some, true, sealed)}, open, missing, true},
		{[][]any{row("stdout", 0, nil, true, sealed)}, missing, open, true},
	}
}

func checkStreamStates(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()

	read := func(instance string) workloads.Instance {
		got, err := fixture.records.ReadInstance(ctx, defaultProject,
			fixture.parents[instance], instance)
		must(t, err)

		return got
	}

	for _, row := range streamCases() {
		instance := fixture.instance(ctx, t)

		const insert = `INSERT INTO workload_outputs
			(instance_id, stream, complete_size, expected_size, is_missing, sealed_at)
			VALUES ($1, $2, $3, $4, $5, $6)`

		for _, values := range row.rows {
			_, err := fixture.database.ExecContext(ctx, insert,
				append([]any{fixture.key("workload_instance", instance)}, values...)...)
			must(t, err)
		}

		got := read(instance)
		if got.Stdout.State() != row.stdout || got.Stderr.State() != row.stderr ||
			got.OutputMissing != row.missing {
			t.Errorf("%v: got %s, %s, missing %t, want %s, %s, %t", row.rows, got.Stdout.State(),
				got.Stderr.State(), got.OutputMissing, row.stdout, row.stderr, row.missing)
		}
	}

	instance := fixture.instance(ctx, t)
	execute(t, fixture.database, "UPDATE workload_instances SET is_output_missing=true")

	if !read(instance).OutputMissing {
		t.Error("the instance's own mark doesn't show")
	}
}

func checkParts(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()
	fixture.empty(t)

	instance := fixture.instance(ctx, t)
	key := fixture.key("workload_instance", instance)

	_, err := fixture.database.ExecContext(ctx, "INSERT INTO workload_outputs "+
		"(instance_id, stream, complete_size, is_missing) VALUES ($1, 'stdout', 4, false)", key)
	must(t, err)

	part := func(offset int) error {
		ref := fixture.unattached(ctx, t, instance, "part")

		_, err := fixture.database.ExecContext(ctx, "INSERT INTO workload_output_parts "+
			"(instance_id, stream, part_offset, size, digest, content_id) "+
			"VALUES ($1, 'stdout', $2, 4, $3, $4)",
			key, offset, ref.Digest, fixture.key("workload_content", ref.ID))
		if err == nil {
			fixture.age(ctx, t, ref.ID)
		}

		return errors.Join(err)
	}
	must(t, part(0))

	if part(0) == nil {
		t.Error("an offset exists twice")
	}

	// The part's content is old, and stays. The refused one has no reference.
	now := time.Now().Add(domain.UnreferencedContentAge + time.Hour)
	found, err := fixture.records.ExpiredContent(
		ctx,
		now,
		now.Add(-domain.UnreferencedContentAge),
		typeid.New("workload_content", time.Unix(0, 0), idbytes.New()),
	)
	must(t, err)
	must(t, fixture.service.Sweep(ctx))

	if len(found) != 1 || fixture.states(t)["available"] != 2 {
		t.Errorf("got the expired content %v and the records %v", found, fixture.states(t))
	}
}

// Patches checks storing, repeating, refusing, and sweeping workspace patches on both databases.
func Patches(t *testing.T, store *Server, database *sql.DB, postgres bool) {
	t.Helper()

	life := &lifecycle{newContentFixture(t, store, database, postgres)}
	life.empty(t)

	ctx, mine, other := t.Context(), life.worker(t), life.worker(t)
	instance := life.claimed(ctx, t, mine)
	claim, first := mine.claim(instance), []byte("diff --git a/f b/f\r\n\x00\xff")
	sum, big := domain.Digest(first), []byte(strings.Repeat("x", workloads.MaxPatchSize+1))
	send := func(c workloads.Claim, digest string, data []byte) error {
		return errors.Join(life.service.StorePatch(ctx,
			workloads.PatchUpload{Claim: c, Digest: digest}, bytes.NewReader(data)))
	}

	admit := func(c workloads.Claim, digest string) error {
		return errors.Join(life.service.AdmitPatch(ctx,
			workloads.PatchUpload{Claim: c, Digest: digest}))
	}

	wantError(t, send(other.claim(instance), sum, first), workloads.ErrWorkloadNotFound)
	wantError(t, admit(other.claim(instance), sum), workloads.ErrWorkloadNotFound)

	bad := claim
	bad.Run++
	wantError(t, send(bad, sum, first), workloads.ErrPatchRefused)
	wantError(t, admit(bad, sum), workloads.ErrPatchRefused)
	must(t, admit(claim, sum))
	wantError(t, send(claim, domain.Digest(nil), first), workloads.ErrContentDigest)
	wantError(t, send(claim, sum, big), workloads.ErrContentTooLarge)

	must(t, send(claim, sum, first))
	must(t, send(claim, sum, first))
	wantError(t, send(claim, domain.Digest([]byte("o")), []byte("o")), workloads.ErrPatchConflict)
	must(t, admit(claim, sum))
	wantError(t, admit(claim, domain.Digest([]byte("o"))), workloads.ErrPatchConflict)
	empty := life.claimed(ctx, t, mine)
	must(t, send(mine.claim(empty), domain.Digest(nil), nil))
	checkPatchRead(t, life, mine, map[string][]byte{instance: first, empty: nil})

	must(t, life.end(ctx, claim, exited(0)))
	must(t, send(claim, sum, first))
	must(t, admit(claim, sum))

	ended := life.claimed(ctx, t, mine)
	must(t, life.end(ctx, mine.claim(ended), exited(0)))
	wantError(t, send(mine.claim(ended), sum, first), workloads.ErrPatchRefused)
	wantError(t, admit(mine.claim(ended), sum), workloads.ErrPatchRefused)
	checkPatchSweep(t, life, instance, first, sum)
}

// checkPatchRead reads each instance's stored patch, through its own workload only.
func checkPatchRead(t *testing.T, life *lifecycle, mine *testWorker, want map[string][]byte) {
	t.Helper()

	ctx := t.Context()
	bare := life.claimed(ctx, t, mine)

	for instance, patch := range want {
		got, err := life.service.ReadPatch(ctx, life.parents[instance], instance)
		must(t, err)

		stored := life.read(ctx, t, instance).Patch.Stored
		if !bytes.Equal(got, patch) || stored == nil || stored.Size != int64(len(patch)) ||
			stored.Digest != domain.Digest(patch) {
			t.Errorf("read %q and %+v, want %q", got, stored, patch)
		}

		_, err = life.service.ReadPatch(ctx, life.parents[bare], instance)
		wantError(t, err, workloads.ErrWorkloadNotFound)
	}

	_, err := life.service.ReadPatch(ctx, life.parents[bare], bare)
	wantError(t, err, workloads.ErrNoPatch)

	if stored := life.read(ctx, t, bare).Patch.Stored; stored != nil {
		t.Errorf("an instance without a patch has %+v", stored)
	}
}

func checkPatchSweep(t *testing.T, life *lifecycle, instance string, first []byte, sum string) {
	t.Helper()

	var contentKey, digest string

	var size int64

	var inst, stream sql.NullString

	var kept, dropped int

	ctx := t.Context()
	must(t, life.database.QueryRowContext(ctx,
		`SELECT p.size, p.digest, c.id, c.instance_id, c.stream FROM workload_patches p
		JOIN workload_content c ON c.id=p.content_id WHERE p.instance_id=$1`,
		life.key("workload_instance", instance)).Scan(&size, &digest, &contentKey, &inst, &stream))

	if size != int64(len(first)) || digest != sum || inst.Valid || stream.Valid {
		t.Fatalf("stored patch size=%d digest=%q inst=%v stream=%v", size, digest, inst, stream)
	}

	orphan := life.unattached(ctx, t, instance, "orphan")
	execute(t, life.database,
		`UPDATE workload_content SET write_until='2026-01-01T00:00:00.000000Z',
		available_at='2026-01-01T00:00:00.000000Z'`)
	must(t, life.service.Sweep(ctx))
	must(t, life.database.QueryRowContext(ctx,
		`SELECT (SELECT count(*) FROM workload_content WHERE id=$1),
		(SELECT count(*) FROM workload_content WHERE id=$2)`,
		contentKey, life.key("workload_content", orphan.ID)).Scan(&kept, &dropped))

	if kept != 1 || dropped != 0 {
		t.Errorf("after sweep kept=%d dropped=%d", kept, dropped)
	}
}
