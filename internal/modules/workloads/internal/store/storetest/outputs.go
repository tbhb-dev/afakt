// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"errors"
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
