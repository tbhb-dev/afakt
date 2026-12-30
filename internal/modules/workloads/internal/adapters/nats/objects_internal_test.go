// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	busnats "go.tbhb.dev/afakt/internal/platform/events/nats"
)

const (
	deployment  = "deployment_test"
	prefix      = deployment + "/"
	leftoverAge = time.Hour
	writeTime   = 5 * time.Minute
)

type storedObject struct {
	name, nuid string
}

// swept is an embedded content store with the records a sweep can consult.
type swept struct {
	objects Objects
	records []storedObject
	next    int
}

func newSwept(t *testing.T) *swept {
	t.Helper()

	bus, err := busnats.Start(t.TempDir())
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	objects, err := Open(limit(t), bus)
	requireOK(t, err)

	return &swept{objects: objects, records: nil, next: 0}
}

func limit(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)

	return ctx
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func use(t *testing.T, bus busnats.Bus, action func(context.Context, jetstream.JetStream)) {
	t.Helper()

	client, err := bus.JetStream()
	requireOK(t, err)
	action(limit(t), client)
}

func (s *swept) recorded(_ context.Context, name, nuid string) (bool, error) {
	for _, row := range s.records {
		if row.name == name || row.nuid == nuid {
			return true, nil
		}
	}

	return false, nil
}

func (s *swept) sweepAt(t *testing.T, ahead time.Duration) {
	t.Helper()

	requireOK(t, s.objects.RemoveLeftovers(limit(t), prefix,
		time.Now().Add(ahead-leftoverAge), s.recorded))
}

func (s *swept) upload(t *testing.T, data []byte) (storedObject, error) {
	t.Helper()

	s.next++
	name := prefix + strconv.Itoa(s.next)

	nuid, err := s.objects.Put(limit(t), name, data)
	if err != nil {
		return storedObject{}, errors.Join(err)
	}

	row := storedObject{name: name, nuid: nuid}
	s.records = append(s.records, row)

	return row, nil
}

// messages counts the messages of the bucket's stream under each subject's start.
func (s *swept) messages(t *testing.T) (uint64, uint64) {
	t.Helper()

	var chunks, metadata uint64

	use(t, s.objects.bus, func(ctx context.Context, client jetstream.JetStream) {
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

	use(t, s.objects.bus, func(ctx context.Context, client jetstream.JetStream) {
		for range chunks {
			_, err := client.Publish(ctx, chunkSubjects+nuid, []byte("half"))
			requireOK(t, err)
		}
	})
}

// kept checks that an object still has exactly its bytes.
func (s *swept) kept(t *testing.T, ref storedObject, want []byte) {
	t.Helper()

	got, err := s.objects.Get(limit(t), ref.name, ref.nuid, int64(len(want)))
	requireOK(t, err)

	if !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes of %s, want %d", len(got), ref.name, len(want))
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
	store.sweepAt(t, leftoverAge-time.Minute)

	if got, _ := store.messages(t); got != chunks+more {
		t.Fatalf("a young leftover: got %d chunks, want %d", got, chunks+more)
	}

	store.sweepAt(t, leftoverAge+time.Minute)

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

	var meta jetstream.ObjectMeta

	// A record of a writer that's storing this name, without its NUID yet.
	meta.Name = prefix + "going"
	store.records = append(store.records, storedObject{name: meta.Name, nuid: ""})

	ctx := limit(t)
	client, err := store.objects.bus.JetStream()
	requireOK(t, err)

	bucket, err := client.ObjectStore(ctx, contentBucket)
	if err != nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})

	go func() {
		_, err := bucket.Put(ctx, meta, reader)
		done <- err
	}()

	_, err = writer.Write(part)
	requireOK(t, err)

	for chunks, _ := store.messages(t); chunks == 0 && ctx.Err() == nil; chunks, _ = store.messages(t) {
		time.Sleep(10 * time.Millisecond)
	}

	store.sweepAt(t, writeTime)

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
	objects := store.objects

	for _, name := range []string{deployment + "/late", deployment + "/marked", "other/theirs"} {
		_, err := objects.Put(limit(t), name, []byte(name))
		requireOK(t, err)
	}

	use(t, store.objects.bus, func(ctx context.Context, client jetstream.JetStream) {
		bucket, err := client.ObjectStore(ctx, contentBucket)
		requireOK(t, err)
		requireOK(t, bucket.Delete(ctx, deployment+"/marked"))
	})

	store.sweepAt(t, time.Minute)

	if chunks, metadata := store.messages(t); chunks != 2 || metadata != 3 {
		t.Fatalf("young: got %d chunks and %d metadata, want 2 and 3", chunks, metadata)
	}

	store.sweepAt(t, leftoverAge+time.Minute)

	if chunks, metadata := store.messages(t); chunks != 1 || metadata != 1 {
		t.Fatalf("old: got %d chunks and %d metadata, want 1 and 1", chunks, metadata)
	}
}

// changing is a store in which something happens right before the sweep reads an
// old leftover again.
type changing struct {
	messages

	happen func()
}

func (c changing) newestChunk(ctx context.Context, nuid string) (objectMessage, bool, error) {
	newest, found, err := c.messages.newestChunk(ctx, nuid)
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

			objects := changing{messages: store.objects, happen: func() {
				use(t, store.objects.bus, func(ctx context.Context, client jetstream.JetStream) {
					_, err := client.Publish(ctx, test.subject, []byte(test.data))
					requireOK(t, err)
				})
			}}
			cleanup := sweep{
				objects:  objects,
				before:   time.Now().Add(time.Minute),
				recorded: store.recorded,
			}
			requireOK(t, cleanup.remove(limit(t), prefix))

			if chunks, _ := store.messages(t); chunks != test.chunks {
				t.Errorf("got %d chunks, want %d", chunks, test.chunks)
			}
		})
	}
}

func TestLeftoversKeepNewOrUnreadRecord(t *testing.T) {
	t.Parallel()

	for name, lookupErr := range map[string]error{
		"new record": nil, "unread record": context.DeadlineExceeded,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := newSwept(t)
			ctx := limit(t)
			name := prefix + "record"
			want := []byte("output")
			nuid, err := store.objects.Put(ctx, name, want)
			requireOK(t, err)

			calls := 0
			recorded := func(context.Context, string, string) (bool, error) {
				calls++
				if calls == 1 {
					return false, nil
				}

				return lookupErr == nil, lookupErr
			}

			err = store.objects.RemoveLeftovers(ctx, prefix, time.Now().Add(time.Minute), recorded)
			if !errors.Is(err, lookupErr) {
				t.Errorf("sweep: got %v, want %v", err, lookupErr)
			}

			if calls != 2 {
				t.Errorf("got %d record lookups, want 2", calls)
			}

			store.kept(t, storedObject{name: name, nuid: nuid}, want)
		})
	}
}

// A full bucket refuses a write, and has room again after the expiry, without a
// delete marker that wouldn't fit.
func TestFullBucketHasRoomAgain(t *testing.T) {
	t.Parallel()

	store := newSwept(t)

	use(t, store.objects.bus, func(ctx context.Context, client jetstream.JetStream) {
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
		// The application removes the recorded objects when they expire.
		// The leftover sweep removes what the refused writes left.
		for _, row := range store.records {
			requireOK(t, store.objects.Remove(limit(t), row.name, row.nuid))
		}

		store.records = nil
		store.sweepAt(t, leftoverAge+time.Minute)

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
		if errors.Is(err, workloads.ErrContentStoreFull) {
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
	objects := store.objects
	nuid, err := objects.Put(limit(t), "name", []byte("bytes"))
	requireOK(t, err)

	damaged := func(name, id string) {
		_, err := objects.Get(limit(t), name, id, 5)
		if !errors.Is(err, workloads.ErrContentDamaged) {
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

	requireOK(t, objects.purgeChunks(limit(t), nuid, 1<<62))

	got, err := objects.Get(limit(t), "name", nuid, 5)
	if err != nil || len(got) != 0 {
		t.Errorf("a gone chunk: got %q, %v", got, err)
	}

	requireOK(t, objects.Remove(limit(t), "name", nuid))
	requireOK(t, objects.Remove(limit(t), "name", ""))

	for _, subject := range []string{"*", ">", ""} {
		if objects.purgeChunks(limit(t), subject, 1) == nil {
			t.Errorf("purged the chunks of %q", subject)
		}
	}

	use(t, store.objects.bus, func(ctx context.Context, client jetstream.JetStream) {
		requireOK(t, client.DeleteObjectStore(ctx, contentBucket))
	})

	_, err = store.upload(t, []byte("no bucket"))
	if !errors.Is(err, workloads.ErrContentStoreUnavailable) {
		t.Errorf("without a bucket: got %v", err)
	}
}

// Metadata that doesn't parse names bytes that nobody knows, so nothing goes.
func TestLeftoversStayBesideUnreadMetadata(t *testing.T) {
	t.Parallel()

	store := newSwept(t)
	store.interrupt(t, "named", 1)

	use(t, store.objects.bus, func(ctx context.Context, client jetstream.JetStream) {
		_, err := client.Publish(ctx, metaSubject("unread"), []byte("{"))
		requireOK(t, err)
	})

	err := store.objects.RemoveLeftovers(
		limit(t),
		prefix,
		time.Now().Add(time.Minute),
		store.recorded,
	)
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
	objects := store.objects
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

	use(t, store.objects.bus, func(ctx context.Context, client jetstream.JetStream) {
		_, err := client.Publish(ctx, metaSubject("unread"), []byte("{"))
		requireOK(t, err)

		for number := range messagePage + 1 {
			name := strconv.Itoa(number)
			_, err = client.Publish(ctx, metaSubject(name), []byte(`{"name":"`+name+`"}`))
			requireOK(t, err)
		}
	})

	pages := 0
	err := store.objects.walkMetadata(limit(t), 0, func([]metadata) { pages++ })

	if !errors.Is(err, errMetadata) || pages != 0 {
		t.Errorf("got %d pages and %v", pages, err)
	}
}

// TestContentRoundTrip reads command output through the same interface as the use cases.
func TestContentRoundTrip(t *testing.T) {
	t.Parallel()

	store := newSwept(t)

	var objects app.ContentStore = store.objects

	name := prefix + "output"
	want := bytes.Repeat([]byte("output from a workload\n"), 15_000)
	ctx := limit(t)
	nuid, err := objects.Put(ctx, name, want)
	requireOK(t, err)

	if nuid == "" {
		t.Fatal("Put returned an empty object ID")
	}

	got, err := objects.Get(ctx, name, nuid, int64(len(want)))
	requireOK(t, err)

	if !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes, want %d", len(got), len(want))
	}

	short, err := objects.Get(ctx, name, nuid, 1)
	requireOK(t, err)

	const chunkSize = 128 << 10

	if len(short) != chunkSize || !bytes.Equal(short, want[:chunkSize]) {
		t.Fatalf("short read got %d bytes, want one chunk of %d bytes", len(short), chunkSize)
	}

	requireOK(t, objects.Remove(ctx, name, nuid))

	_, err = objects.Get(ctx, name, nuid, int64(len(want)))
	if !errors.Is(err, workloads.ErrContentDamaged) {
		t.Errorf("read after removal: got %v", err)
	}

	if chunks, metadata := store.messages(t); chunks != 0 || metadata != 0 {
		t.Errorf("after removal: got %d chunks and %d metadata", chunks, metadata)
	}
}
