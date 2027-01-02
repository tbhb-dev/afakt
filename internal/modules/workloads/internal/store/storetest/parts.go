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

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// partFixture is a content fixture with a worker that can claim instances.
type partFixture struct {
	*contentFixture

	worker string // The worker's key.
}

// claimNumber is the reservation of each claim here.
const claimNumber = 2

// claimed adds an instance that the worker has claimed.
func (fixture *partFixture) claimed(ctx context.Context, t *testing.T) string {
	t.Helper()

	instance := fixture.instance(ctx, t)
	must(t, ClaimInstance(ctx, fixture.database, fixture.key("workload_instance", instance),
		fixture.worker, claimNumber))

	return instance
}

func part(instance string, stream workloads.Stream, offset int, data []byte) workloads.OutputPart {
	return workloads.OutputPart{
		InstanceID:  instance,
		WorkerID:    statusWorker,
		Run:         1,
		Reservation: claimNumber,
		Stream:      stream,
		Offset:      int64(offset),
		Size:        0,
		Digest:      domain.Digest(data),
	}
}

func (fixture *partFixture) send(
	ctx context.Context, sent workloads.OutputPart, data []byte,
) (workloads.OutputAnswer, error) {
	answer, err := fixture.service.StoreOutput(ctx, sent, bytes.NewReader(data))

	return answer, errors.Join(err)
}

// stored returns the parts and the size of both streams of an instance.
func (fixture *partFixture) stored(ctx context.Context, t *testing.T, instance string) (int, int) {
	t.Helper()

	var parts, size int

	const query = `SELECT count(*), CAST(coalesce(sum(size), 0) AS bigint)
		FROM workload_output_parts WHERE instance_id=$1`

	must(t, fixture.database.QueryRowContext(ctx, query,
		fixture.key("workload_instance", instance)).Scan(&parts, &size))

	return parts, size
}

func (fixture *partFixture) read(
	ctx context.Context,
	t *testing.T,
	instance string,
) workloads.Instance {
	t.Helper()

	got, err := fixture.records.ReadInstance(ctx, defaultProject,
		fixture.parents[instance], instance)
	must(t, err)

	return got
}

// OutputParts checks who may send output, how parts follow each other, and each
// limit.
func OutputParts(t *testing.T, store *Server, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := &partFixture{
		contentFixture: newContentFixture(t, store, database, postgres),
		worker:         addWorker(t, store, database),
	}
	fixture.empty(t)

	checkWhoMaySend(t, fixture)
	checkOrder(t, fixture)
	checkAtOnce(t, fixture)
	checkFloods(t, fixture)
	checkWritesCount(t, fixture)
	checkRead(t, fixture)
}

func checkWhoMaySend(t *testing.T, fixture *partFixture) {
	t.Helper()

	ctx := t.Context()
	data := []byte("output")
	instance, waiting := fixture.claimed(ctx, t), fixture.instance(ctx, t)

	for name, change := range map[string]func(*workloads.OutputPart){
		"the wrong worker":           func(p *workloads.OutputPart) { p.WorkerID = workerPrefix + "7" },
		"an old run":                 func(p *workloads.OutputPart) { p.Run = 2 },
		"a wrong reservation":        func(p *workloads.OutputPart) { p.Reservation = 3 },
		"an instance before a claim": func(p *workloads.OutputPart) { p.InstanceID = waiting },
	} {
		sent := part(instance, workloads.Stdout, 0, data)
		change(&sent)

		want := workloads.ErrOutputRefused
		// Another worker's instance, and one without a worker, don't exist for it.
		if name == "the wrong worker" || name == "an instance before a claim" {
			want = workloads.ErrWorkloadNotFound
		}

		_, err := fixture.send(ctx, sent, data)
		if !errors.Is(err, want) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	missing := part(instancePrefix+"z", workloads.Stdout, 0, data)
	_, err := fixture.send(ctx, missing, data)
	wantError(t, err, workloads.ErrWorkloadNotFound)

	_, err = fixture.send(ctx, part(instance, workloads.Stdout, 0, []byte("other")), data)
	wantError(t, err, workloads.ErrContentDigest)

	_, err = fixture.send(ctx, part(instance, workloads.Stdout, 0, nil), nil)
	wantError(t, err, workloads.ErrContentSize)

	if parts, _ := fixture.stored(ctx, t, instance); parts != 0 || fixture.objects.count() != 0 {
		t.Errorf("a refusal left %d parts and %d objects", parts, fixture.objects.count())
	}

	checkAfterEnd(t, fixture, instance)
}

// An ended instance takes only the repetition of a part that's stored.
func checkAfterEnd(t *testing.T, fixture *partFixture, instance string) {
	t.Helper()

	ctx := t.Context()
	data := []byte("last words")
	sent := part(instance, workloads.Stderr, 0, data)

	first, err := fixture.send(ctx, sent, data)
	must(t, err)

	execute(t, fixture.database, "UPDATE workload_instances SET state='ended', "+
		"outcome='stopped', ended_at=created_at WHERE claimed_at IS NOT NULL AND ended_at IS NULL")

	again, err := fixture.send(ctx, sent, data)
	must(t, err)

	want := workloads.OutputAnswer{NextOffset: int64(len(data)), Stop: false}
	if first != want || again != want {
		t.Errorf("got %+v, then %+v after the end, want %+v", first, again, want)
	}

	for _, next := range []workloads.OutputPart{
		part(instance, workloads.Stderr, len(data), data),
		part(instance, workloads.Stdout, 0, data),
	} {
		_, err = fixture.send(ctx, next, data)
		wantError(t, err, workloads.ErrOutputRefused)
	}

	// Even a repetition needs the claim.
	sent.Run = 2
	_, err = fixture.send(ctx, sent, data)
	wantError(t, err, workloads.ErrOutputRefused)
}

// Each part follows directly on the last one.
func checkOrder(t *testing.T, fixture *partFixture) {
	t.Helper()

	ctx := t.Context()
	instance := fixture.claimed(ctx, t)
	send := func(offset int, data string) (workloads.OutputAnswer, error) {
		return fixture.send(
			ctx,
			part(instance, workloads.Stdout, offset, []byte(data)),
			[]byte(data),
		)
	}

	_, err := send(1, "gap")
	wantError(t, err, workloads.ErrOutputConflict)

	answer, err := send(0, "one ")
	must(t, err)

	if answer.NextOffset != int64(len("one ")) || answer.Stop {
		t.Errorf("got %+v", answer)
	}

	_, err = send(len("one "), "two")
	must(t, err)

	again, err := send(0, "one ")
	must(t, err)

	if again != answer {
		t.Errorf("a repetition got %+v, want %+v", again, answer)
	}

	for _, refused := range []struct {
		offset int
		data   string
	}{{0, "eno "}, {0, "one, longer"}, {2, "overlap"}, {8, "gap"}} {
		_, err = send(refused.offset, refused.data)
		wantError(t, err, workloads.ErrOutputConflict)
	}

	const written = len("one two")

	got := fixture.read(ctx, t, instance)
	parts, size := fixture.stored(ctx, t, instance)

	if parts != 2 || size != written || got.Stdout.Size != int64(written) {
		t.Errorf("got %d parts of %d bytes, and the stream at %d", parts, size, got.Stdout.Size)
	}

	// A sealed stream takes no more, so that nothing that's missing comes back.
	execute(t, fixture.database, "UPDATE workload_outputs SET expected_size=10, "+
		"sealed_at='2026-12-02T00:00:00.000000Z' WHERE complete_size=7")

	answer, err = send(written, "end")
	must(t, err)

	if !answer.Stop || fixture.read(ctx, t, instance).Stdout.State() != workloads.StreamMissing {
		t.Errorf("a sealed stream took a part: %+v", answer)
	}
}

// The same part twice at once is stored once, and both get the same answer.
func checkAtOnce(t *testing.T, fixture *partFixture) {
	t.Helper()

	ctx := t.Context()

	const rounds = 10

	for range rounds {
		fixture.empty(t)

		instance := fixture.claimed(ctx, t)
		data := []byte("twice")
		sent := part(instance, workloads.Stdout, 0, data)

		var (
			both    sync.WaitGroup
			answers [2]workloads.OutputAnswer
			errs    [2]error
		)

		for index := range answers {
			both.Go(func() { answers[index], errs[index] = fixture.send(ctx, sent, data) })
		}

		both.Wait()
		must(t, errors.Join(errs[0], errs[1]))

		parts, size := fixture.stored(ctx, t, instance)
		if answers[0] != answers[1] || answers[0].NextOffset != int64(len(data)) || parts != 1 ||
			size != len(data) {
			t.Fatalf("got %+v, and %d parts of %d bytes", answers, parts, size)
		}

		must(t, fixture.service.Sweep(ctx))

		if states := fixture.states(t); states["available"] != 1 || len(states) != 1 ||
			fixture.objects.count() != 1 {
			t.Fatalf("got the records %v and %d objects", states, fixture.objects.count())
		}
	}
}

// fill sends parts of one size to a stream until it has count more of them.
func (fixture *partFixture) fill(
	ctx context.Context, t *testing.T, instance string, stream workloads.Stream, count, size int,
) {
	t.Helper()

	data := []byte(strings.Repeat("o", size))

	for index := range count {
		answer, err := fixture.send(ctx, part(instance, stream, index*size, data), data)
		must(t, err)

		if answer.Stop {
			t.Fatalf("part %d of %d bytes was refused", index, size)
		}
	}
}

// refusedForGood sends a part beyond a limit, and expects the stream to miss it.
func (fixture *partFixture) refusedForGood(
	ctx context.Context, t *testing.T, instance string, stream workloads.Stream, offset, size int,
) {
	t.Helper()

	before, _ := fixture.stored(ctx, t, instance)

	for _, length := range []int{size, 1} {
		data := []byte(strings.Repeat("o", length))
		answer, err := fixture.send(ctx, part(instance, stream, offset, data), data)
		must(t, err)

		if !answer.Stop || answer.NextOffset != int64(offset) {
			t.Errorf("%d bytes at %d: got %+v, want a stop", length, offset, answer)
		}
	}

	got := fixture.read(ctx, t, instance)
	output := got.Stdout

	if stream == workloads.Stderr {
		output = got.Stderr
	}

	if after, _ := fixture.stored(ctx, t, instance); after != before ||
		output.State() != workloads.StreamMissing || !got.OutputMissing {
		t.Errorf("got %d parts after %d, the stream %s", after, before, output.State())
	}
}

func checkFloods(t *testing.T, fixture *partFixture) {
	t.Helper()

	ctx := t.Context()
	fixture.empty(t)

	const (
		large  = domain.MaxOutputPartSize
		stream = domain.MaxOutputStreamSize / large
		rest   = (domain.MaxOutputInstanceSize - domain.MaxOutputStreamSize) / large
	)

	oversized := fixture.claimed(ctx, t)
	fixture.refusedForGood(ctx, t, oversized, workloads.Stdout, 0, large+1)

	many := fixture.claimed(ctx, t)
	fixture.fill(ctx, t, many, workloads.Stdout, domain.MaxOutputStreamParts, 1)
	fixture.refusedForGood(ctx, t, many, workloads.Stdout, domain.MaxOutputStreamParts, 1)

	long := fixture.claimed(ctx, t)
	fixture.fill(ctx, t, long, workloads.Stdout, stream, large)
	fixture.refusedForGood(ctx, t, long, workloads.Stdout, domain.MaxOutputStreamSize, 1)

	// The other stream takes the rest of the instance's limit, and no byte more.
	fixture.fill(ctx, t, long, workloads.Stderr, rest, large)
	fixture.refusedForGood(ctx, t, long, workloads.Stderr, rest*large, 1)

	// Another instance can still write.
	fixture.fill(ctx, t, fixture.claimed(ctx, t), workloads.Stdout, 1, large)
}

// What's being written to the other stream counts against the instance's limit.
func checkWritesCount(t *testing.T, fixture *partFixture) {
	t.Helper()

	ctx := t.Context()
	fixture.empty(t)

	const (
		large  = domain.MaxOutputPartSize
		stream = domain.MaxOutputStreamSize / large
		rest   = (domain.MaxOutputInstanceSize - domain.MaxOutputStreamSize) / large
	)

	// Both streams have room of their own. Only the instance is nearly full.
	instance := fixture.claimed(ctx, t)
	fixture.fill(ctx, t, instance, workloads.Stdout, stream-1, large)
	fixture.fill(ctx, t, instance, workloads.Stderr, rest, large)

	// The last room goes to a write that hasn't ended.
	held, release := make(chan struct{}), make(chan struct{})

	fixture.objects.hold(func() {
		close(held)
		<-release
	})

	data := []byte(strings.Repeat("w", large))
	done := make(chan error, 1)

	go func() {
		_, err := fixture.send(ctx, part(instance, workloads.Stderr, rest*large, data), data)
		done <- err
	}()

	<-held

	answer, err := fixture.send(ctx,
		part(instance, workloads.Stdout, (stream-1)*large, data[:1]), data[:1])

	close(release)
	must(t, err)
	must(t, <-done)

	if !answer.Stop {
		t.Errorf("a write beside one that fills the instance: got %+v", answer)
	}

	if _, size := fixture.stored(ctx, t, instance); size != domain.MaxOutputInstanceSize {
		t.Errorf("got %d bytes, want %d", size, domain.MaxOutputInstanceSize)
	}
}

// A read returns exact bytes across the borders of parts, also after the worker
// is gone, and an explicit error for a part that's damaged or gone.
func checkRead(t *testing.T, fixture *partFixture) {
	t.Helper()

	ctx := t.Context()
	fixture.empty(t)

	instance := fixture.claimed(ctx, t)
	whole := ""

	for _, data := range []string{"first ", "second ", "third"} {
		sent := part(instance, workloads.Stdout, len(whole), []byte(data))
		_, err := fixture.send(ctx, sent, []byte(data))
		must(t, err)

		whole += data
	}

	// The worker is gone.
	execute(t, fixture.database,
		"UPDATE workers SET removed_at='2026-12-02T00:00:00.000000Z' WHERE name='eight'")

	var asked workloads.OutputQuery

	asked.ProjectID, asked.InstanceID, asked.Stream = defaultProject, instance, workloads.Stdout
	asked.WorkloadID = fixture.parents[instance]

	read := func(offset, size int) (workloads.OutputSlice, error) {
		asked.Offset, asked.Size = int64(offset), int64(size)
		slice, err := fixture.service.ReadOutput(ctx, asked)

		return slice, errors.Join(err)
	}

	for offset := range len(whole) + 1 {
		for size := 1; size <= len(whole); size++ {
			slice, err := read(offset, size)
			must(t, err)

			want := whole[offset:min(offset+size, len(whole))]
			if string(slice.Data) != want || slice.End != int64(offset+len(want)) ||
				slice.State != workloads.StreamOpen {
				t.Fatalf("%d bytes at %d: got %q up to %d", size, offset, slice.Data, slice.End)
			}
		}
	}

	_, err := read(len(whole)+1, 1)
	wantError(t, err, workloads.ErrOutputOffset)

	checkReadRefusals(t, fixture, asked)
	checkDamage(t, fixture, read)
}

// A read finds only an instance of its project and workload. A stream without output
// is empty so far.
func checkReadRefusals(t *testing.T, fixture *partFixture, asked workloads.OutputQuery) {
	t.Helper()

	ctx := t.Context()
	asked.Offset, asked.Size = 0, domain.MaxOutputPartSize

	other := asked
	other.Stream = workloads.Stderr
	slice, err := fixture.service.ReadOutput(ctx, other)
	must(t, err)

	if len(slice.Data) != 0 || slice.End != 0 || slice.State != workloads.StreamOpen {
		t.Errorf("a stream without output: got %+v", slice)
	}

	for _, change := range []func(*workloads.OutputQuery){
		func(q *workloads.OutputQuery) { q.ProjectID = "project_01kc000000e008000000000002" },
		func(q *workloads.OutputQuery) { q.WorkloadID = workloadPrefix + "z" },
		func(q *workloads.OutputQuery) { q.InstanceID = instancePrefix + "z" },
	} {
		other = asked
		change(&other)

		_, err = fixture.service.ReadOutput(ctx, other)
		wantError(t, err, workloads.ErrWorkloadNotFound)
	}
}

func checkDamage(
	t *testing.T, fixture *partFixture,
	read func(offset, size int) (workloads.OutputSlice, error),
) {
	t.Helper()

	for _, remove := range []bool{false, true} {
		fixture.objects.damage(remove)

		slice, err := read(0, domain.MaxOutputPartSize)
		wantError(t, err, workloads.ErrContentDamaged)

		if len(slice.Data) != 0 {
			t.Errorf("removed %t: got %q beside the error", remove, slice.Data)
		}
	}

	// A part whose record is gone leaves a gap, which is damage too.
	execute(t, fixture.database, "DELETE FROM workload_output_parts WHERE part_offset=0")

	_, err := read(0, domain.MaxOutputPartSize)
	wantError(t, err, workloads.ErrContentDamaged)
}
