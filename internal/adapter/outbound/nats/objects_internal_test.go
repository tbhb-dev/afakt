// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/app/workload/content"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const deployment = "deployment_test"

// register is the records of content in memory. Nothing refers to any of it.
type register struct {
	content.Records

	rows map[string]registered
}

type registered struct {
	workload.Content

	state     string
	available time.Time
}

func (*register) DeploymentID(context.Context) (string, error) { return deployment, nil }

func (r *register) BeginContent(_ context.Context, record workload.Content) error {
	r.rows[record.ID] = registered{Content: record, state: "writing", available: time.Time{}}

	return nil
}

func (r *register) CompleteContent(_ context.Context, id, nuid string, now time.Time) error {
	row := r.rows[id]
	row.ObjectNUID, row.state, row.available = nuid, "available", now
	r.rows[id] = row

	return nil
}

func (r *register) DiscardContent(_ context.Context, id string, _ time.Time) error {
	return r.mark(id)
}

func (r *register) ExpiredContent(
	_ context.Context, now, before time.Time, after string,
) ([]string, error) {
	var expired []string

	for _, key := range slices.Sorted(maps.Keys(r.rows)) {
		row := r.rows[key]
		old := row.state == "writing" && row.WriteUntil.Before(now) ||
			row.state == "available" && row.available.Before(before)

		if old && key > after {
			expired = append(expired, key)
		}
	}

	return expired, nil
}

func (r *register) MarkContent(_ context.Context, id string, _, _ time.Time) error {
	return r.mark(id)
}

func (r *register) DeletingContent(
	_ context.Context, after string,
) ([]workload.Content, error) {
	var deleting []workload.Content

	for _, key := range slices.Sorted(maps.Keys(r.rows)) {
		if r.rows[key].state == "deleting" && key > after {
			deleting = append(deleting, r.rows[key].Content)
		}
	}

	return deleting, nil
}

func (r *register) RemoveContent(_ context.Context, id string) error {
	delete(r.rows, id)

	return nil
}

func (r *register) HasContent(_ context.Context, name, nuid string) (bool, error) {
	for _, row := range r.rows {
		if row.ObjectName == name || row.ObjectNUID == nuid {
			return true, nil
		}
	}

	return false, nil
}

func (r *register) mark(id string) error {
	row := r.rows[id]
	row.state = "deleting"
	r.rows[id] = row

	return nil
}

// swept is a bus with its content service, whose clock a test moves ahead.
type swept struct {
	bus     Bus
	records *register
	service *content.Service
	ahead   time.Duration
}

func newSwept(t *testing.T) *swept {
	t.Helper()

	result := &swept{
		bus: ensured(t, "", t.TempDir()), records: &register{nil, map[string]registered{}},
		service: nil, ahead: 0,
	}
	result.service = content.New(result.records, "project",
		func() time.Time { return time.Now().Add(result.ahead) })
	result.service.Connect(result.bus.Objects())

	return result
}

func (s *swept) sweepAt(t *testing.T, ahead time.Duration) {
	t.Helper()

	s.ahead = ahead
	requireOK(t, s.service.Sweep(limit(t)))
	s.ahead = 0
}

func (s *swept) upload(t *testing.T, data []byte) (workload.ContentRef, error) {
	t.Helper()

	ref, err := s.service.StoreInput(limit(t), int64(len(data)), workload.Digest(data),
		bytes.NewReader(data))

	return ref, errors.Join(err)
}

// messages counts the messages of the bucket's stream under each subject's start.
func (s *swept) messages(t *testing.T) (uint64, uint64) {
	t.Helper()

	var chunks, metadata uint64

	use(t, s.bus, func(ctx context.Context, client jetstream.JetStream) {
		stream, err := client.Stream(ctx, contentStream)
		requireOK(t, err)

		info, err := stream.Info(ctx, jetstream.WithSubjectFilter(">"))
		requireOK(t, err)

		for subject, count := range info.State.Subjects {
			if strings.HasPrefix(subject, chunkSubjects) {
				chunks += count
			} else {
				metadata += count
			}
		}
	})

	return chunks, metadata
}

// interrupt leaves the chunks of a write that ended before its metadata.
func (s *swept) interrupt(t *testing.T, nuid string, chunks int) {
	t.Helper()

	use(t, s.bus, func(ctx context.Context, client jetstream.JetStream) {
		for range chunks {
			_, err := client.Publish(ctx, chunkSubjects+nuid, []byte("half"))
			requireOK(t, err)
		}
	})
}

// kept checks that an object still has exactly its bytes.
func (s *swept) kept(t *testing.T, ref workload.ContentRef, want []byte) {
	t.Helper()

	row := s.records.rows[ref.ID]
	got, err := s.bus.Objects().Get(limit(t), row.ObjectName, row.ObjectNUID, ref.Size)
	requireOK(t, err)

	if !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes of %s, want %d", len(got), ref.ID, len(want))
	}
}

// more has more chunks than one page of a walk, so a sweep reads several pages.
const more = messagePage + 10

func TestLeftovers(t *testing.T) {
	t.Parallel()

	store := newSwept(t)
	beside := bytes.Repeat([]byte("beside "), 50_000) // Several chunks.
	ref, err := store.upload(t, beside)
	requireOK(t, err)

	chunks, metadata := store.messages(t)
	store.interrupt(t, "leftover", more)

	// A young leftover stays.
	store.sweepAt(t, workload.LeftoverAge-time.Minute)

	if got, _ := store.messages(t); got != chunks+more {
		t.Fatalf("a young leftover: got %d chunks, want %d", got, chunks+more)
	}

	store.sweepAt(t, workload.LeftoverAge+time.Minute)

	if gotChunks, gotMetadata := store.messages(t); gotChunks != chunks || gotMetadata != metadata {
		t.Fatalf("an old leftover: got %d chunks and %d metadata", gotChunks, gotMetadata)
	}

	store.kept(t, ref, beside)
}

// An upload that's still going has chunks and no metadata, and stays.
func TestLeftoversKeepUploadInProgress(t *testing.T) {
	t.Parallel()

	store := newSwept(t)
	reader, writer := io.Pipe()
	done := make(chan error, 1)
	part := bytes.Repeat([]byte("x"), 128<<10)

	var (
		meta jetstream.ObjectMeta
		row  workload.Content
	)

	// A record of a writer that's storing this name, without its NUID yet.
	meta.Name = deployment + "/going"
	row.ID, row.ObjectName, row.WriteUntil = "going", meta.Name, time.Now().Add(time.Hour)
	requireOK(t, store.records.BeginContent(t.Context(), row))

	ctx := limit(t)

	client, err := jetstream.New(store.bus.conn)
	if err != nil {
		t.Fatal(err)

		return
	}

	bucket, err := client.ObjectStore(ctx, contentBucket)
	if err != nil {
		t.Fatal(err)

		return
	}

	go func() {
		_, err := bucket.Put(ctx, meta, reader)
		done <- err
	}()

	_, err = writer.Write(part)
	requireOK(t, err)

	for chunks, _ := store.messages(t); chunks == 0; chunks, _ = store.messages(t) {
		time.Sleep(10 * time.Millisecond)
	}

	store.sweepAt(t, workload.ContentWriteTime)

	if chunks, _ := store.messages(t); chunks != 1 {
		t.Fatalf("got %d chunks of the upload in progress, want 1", chunks)
	}

	requireOK(t, writer.Close())
	requireOK(t, <-done)

	got, err := bucket.GetBytes(ctx, meta.Name)
	requireOK(t, err)

	if !bytes.Equal(got, part) {
		t.Fatalf("got %d bytes, want %d", len(got), len(part))
	}
}

// An object whose record is gone goes after an hour, and so does a delete
// marker. Another database's object stays.
func TestLeftoversFollowRecords(t *testing.T) {
	t.Parallel()

	store := newSwept(t)
	objects := store.bus.Objects()

	for _, name := range []string{deployment + "/late", deployment + "/marked", "other/theirs"} {
		_, err := objects.Put(limit(t), name, []byte(name))
		requireOK(t, err)
	}

	use(t, store.bus, func(ctx context.Context, client jetstream.JetStream) {
		bucket, err := client.ObjectStore(ctx, contentBucket)
		requireOK(t, err)
		requireOK(t, bucket.Delete(ctx, deployment+"/marked"))
	})

	store.sweepAt(t, time.Minute)

	if chunks, metadata := store.messages(t); chunks != 2 || metadata != 3 {
		t.Fatalf("young: got %d chunks and %d metadata, want 2 and 3", chunks, metadata)
	}

	store.sweepAt(t, workload.LeftoverAge+time.Minute)

	if chunks, metadata := store.messages(t); chunks != 1 || metadata != 1 {
		t.Fatalf("old: got %d chunks and %d metadata, want 1 and 1", chunks, metadata)
	}
}

// changing is a store in which something happens right before the sweep reads an
// old leftover again.
type changing struct {
	content.Objects

	happen func()
}

func (c changing) NewestChunk(ctx context.Context, nuid string) (content.Message, bool, error) {
	newest, found, err := c.Objects.NewestChunk(ctx, nuid)
	c.happen()

	return newest, found, errors.Join(err)
}

// Metadata or a chunk that comes after the sweep's first look stays.
func TestLeftoversReadAgain(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		subject, data string
		chunks        uint64
	}{
		"metadata": {metaSubject("late"), `{"name":"late","nuid":"raced"}`, 1},
		"chunk":    {chunkSubjects + "raced", "newer", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := newSwept(t)
			store.interrupt(t, "raced", 1)

			store.service.Connect(changing{store.bus.Objects(), func() {
				use(t, store.bus, func(ctx context.Context, client jetstream.JetStream) {
					_, err := client.Publish(ctx, test.subject, []byte(test.data))
					requireOK(t, err)
				})
			}})
			store.sweepAt(t, workload.LeftoverAge+time.Minute)

			if chunks, _ := store.messages(t); chunks != test.chunks {
				t.Errorf("got %d chunks, want %d", chunks, test.chunks)
			}
		})
	}
}

// A full bucket refuses a write, and has room again after the expiry, without a
// delete marker that wouldn't fit.
func TestFullBucketHasRoomAgain(t *testing.T) {
	t.Parallel()

	store := newSwept(t)

	use(t, store.bus, func(ctx context.Context, client jetstream.JetStream) {
		stream, err := client.Stream(ctx, contentStream)
		requireOK(t, err)

		cfg := stream.CachedInfo().Config
		cfg.MaxBytes = 128 << 10
		_, err = client.UpdateStream(ctx, cfg)
		requireOK(t, err)
	})

	data := bytes.Repeat([]byte("f"), 40<<10)

	for round := range 3 {
		ref, err := store.upload(t, data)
		requireOK(t, err)

		store.fill(t, data)
		// Empty inputs are only metadata, like a delete marker. Once one is
		// refused, a marker has no room either.
		store.fill(t, nil)
		store.kept(t, ref, data)
		// The first sweep removes what's recorded, and the second what the
		// refused writes left.
		store.sweepAt(t, workload.UnreferencedContentAge+time.Hour)
		store.sweepAt(t, workload.LeftoverAge+time.Minute)

		if chunks, metadata := store.messages(t); chunks != 0 || metadata != 0 {
			t.Fatalf("round %d: %d chunks and %d metadata stay", round, chunks, metadata)
		}
	}
}

// fill stores data until the bucket refuses it as full.
func (s *swept) fill(t *testing.T, data []byte) {
	t.Helper()

	const most = 1000

	for range most {
		_, err := s.upload(t, data)
		if errors.Is(err, workload.ErrContentStoreFull) {
			return
		}

		requireOK(t, err)
	}

	t.Fatalf("the bucket took %d objects of %d bytes", most, len(data))
}

// Each way in which the store fails says so with its own error.
func TestObjectsFail(t *testing.T) {
	t.Parallel()

	store := newSwept(t)
	objects := store.bus.Objects()
	nuid, err := objects.Put(limit(t), "name", []byte("bytes"))
	requireOK(t, err)

	damaged := func(name, id string) {
		_, err := objects.Get(limit(t), name, id, 5)
		if !errors.Is(err, workload.ErrContentDamaged) {
			t.Errorf("Get(%s, %s): got %v", name, id, err)
		}
	}
	damaged("gone", nuid)
	damaged("name", "other")

	// A name with other bytes than its record says keeps them.
	err = objects.Remove(limit(t), "name", "other")
	if err == nil {
		t.Error("removed an object that isn't the record's")
	}

	requireOK(t, objects.PurgeChunks(limit(t), nuid, 1<<62))

	got, err := objects.Get(limit(t), "name", nuid, 5)
	if err != nil || len(got) != 0 {
		t.Errorf("a gone chunk: got %q, %v", got, err)
	}

	requireOK(t, objects.Remove(limit(t), "name", nuid))
	requireOK(t, objects.Remove(limit(t), "name", ""))

	for _, subject := range []string{"*", ">", ""} {
		if objects.PurgeChunks(limit(t), subject, 1) == nil {
			t.Errorf("purged the chunks of %q", subject)
		}
	}

	use(t, store.bus, func(ctx context.Context, client jetstream.JetStream) {
		requireOK(t, client.DeleteObjectStore(ctx, contentBucket))
	})

	_, err = store.upload(t, []byte("no bucket"))
	if !errors.Is(err, workload.ErrContentStoreUnavailable) {
		t.Errorf("without a bucket: got %v", err)
	}
}

// Metadata that doesn't parse names bytes that nobody knows, so nothing goes.
func TestLeftoversStayBesideUnreadMetadata(t *testing.T) {
	t.Parallel()

	store := newSwept(t)
	store.interrupt(t, "named", 1)

	use(t, store.bus, func(ctx context.Context, client jetstream.JetStream) {
		_, err := client.Publish(ctx, metaSubject("unread"), []byte("{"))
		requireOK(t, err)
	})

	store.ahead = workload.LeftoverAge + time.Minute

	err := store.service.Sweep(limit(t))
	if !errors.Is(err, errMetadata) {
		t.Errorf("got %v", err)
	}

	if chunks, _ := store.messages(t); chunks != 1 {
		t.Errorf("got %d chunks, want 1", chunks)
	}
}

// A NUID with a wildcard would take the chunks of other objects, so a removal
// refuses it.
func TestRemoveRefusesWildcards(t *testing.T) {
	t.Parallel()

	store := newSwept(t)
	objects := store.bus.Objects()
	nuid, err := objects.Put(limit(t), "name", []byte("bytes"))
	requireOK(t, err)

	for _, wildcard := range []string{"*", ">", nuid + ".", "a b"} {
		if objects.Remove(limit(t), "gone", wildcard) == nil {
			t.Errorf("removed the chunks of %q", wildcard)
		}
	}

	got, err := objects.Get(limit(t), "name", nuid, 5)
	if err != nil || string(got) != "bytes" {
		t.Errorf("the object is %q, %v", got, err)
	}
}

// A walk stops at metadata that doesn't parse, also before later pages, so that
// no caller gets past a message that it couldn't read.
func TestWalkStopsAtUnreadMetadata(t *testing.T) {
	t.Parallel()

	store := newSwept(t)

	use(t, store.bus, func(ctx context.Context, client jetstream.JetStream) {
		_, err := client.Publish(ctx, metaSubject("unread"), []byte("{"))
		requireOK(t, err)

		for number := range messagePage + 1 {
			name := strconv.Itoa(number)
			_, err = client.Publish(ctx, metaSubject(name), []byte(`{"name":"`+name+`"}`))
			requireOK(t, err)
		}
	})

	pages := 0
	err := store.bus.Objects().WalkMetadata(limit(t), 0, func([]content.Metadata) { pages++ })

	if !errors.Is(err, errMetadata) || pages != 0 {
		t.Errorf("got %d pages and %v", pages, err)
	}
}
