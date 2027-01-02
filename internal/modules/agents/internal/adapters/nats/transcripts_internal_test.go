// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"bytes"
	"errors"
	"strconv"
	"testing"

	"github.com/nats-io/nats.go/jetstream"

	busnats "go.tbhb.dev/afakt/internal/platform/events/nats"
)

var _ error = (*jetstream.APIError)(nil)

// 01mb8h1nehf6xvf3sk16jm7zsm shared-stream-appends
func TestTwentySessionsShareTranscriptStreams(t *testing.T) {
	t.Parallel()

	streams := openTestTranscripts(t)
	const sessions = 20

	for _, stream := range []TranscriptStream{streams.Control, streams.Output} {
		t.Run(stream.name, func(t *testing.T) {
			for i := range sessions {
				id := strconv.Itoa(i)
				t.Run(id, func(t *testing.T) {
					t.Parallel()

					seq := appendEvent(t, stream, id, 0, []byte("created"))
					appendEvent(t, stream, id, seq, []byte(id))
				})
			}
		})

		stored, err := stream.client.Stream(t.Context(), stream.name)
		if err != nil || stored == nil {
			t.Fatalf("open %s: %v", stream.name, err)

			return
		}

		if count := stored.CachedInfo().State.Msgs; count != 2*sessions {
			t.Fatalf("%s has %d events, want %d", stream.name, count, 2*sessions)
		}

		for i := range sessions {
			id := strconv.Itoa(i)
			msg, err := stored.GetLastMsgForSubject(t.Context(), stream.prefix+id)
			if err != nil || msg == nil {
				t.Fatalf("read event for session %s: %v", id, err)

				return
			}

			if string(msg.Data) != id {
				t.Errorf("%s event for session %s = %q", stream.name, id, msg.Data)
			}
		}
	}
}

// 01mb82fgqqfvtvbgqhm9e6bbkq stale-subject-sequence
func TestFencedTranscriptAppend(t *testing.T) {
	t.Parallel()

	stream := openTestTranscripts(t).Control
	first := appendEvent(t, stream, "mine", 0, []byte("created"))
	other := appendEvent(t, stream, "another", 0, []byte("created"))
	next := appendEvent(t, stream, "mine", first, []byte("claimed"))

	if !(first < other && other < next) {
		t.Fatalf("stream sequences are %d, %d, %d", first, other, next)
	}

	_, err := stream.Append(t.Context(), "mine", first, []byte("stale"))
	if !errors.Is(err, jetstream.ErrKeyExists) {
		t.Fatalf("stale append: got %v, want wrong last sequence", err)
	}

	appendEvent(t, stream, "mine", next, []byte("prompt"))
}

// 01mb8h1qjyfc8tyjce1684fezz full-stream-append
// 01mb8h1rs0e028gbj1qqdqp6jq purge-one-subject
func TestFullTranscriptStreamKeepsEventsUntilPurge(t *testing.T) {
	t.Parallel()

	streams := openTestTranscripts(t)
	stream := streams.Output
	ctx := t.Context()
	requireOK(t, stream.ensure(ctx, 3<<10))

	first := bytes.Repeat([]byte("a"), 1024)
	second := bytes.Repeat([]byte("b"), 1024)
	seq := appendEvent(t, stream, "one", 0, first)
	other := appendEvent(t, stream, "two", 0, second)

	_, err := stream.Append(ctx, "one", seq, first)
	api, ok := errors.AsType[*jetstream.APIError](err)
	const streamStoreFailed = 10077 // JSStreamStoreFailedF, maximum bytes exceeded.
	if !ok || api.ErrorCode != streamStoreFailed {
		t.Fatalf("append to full stream: %v", err)
	}

	appendEvent(t, streams.Control, "one", 0, []byte("ended"))
	stored, err := stream.client.Stream(ctx, stream.name)
	if err != nil || stored == nil {
		t.Fatalf("open %s: %v", stream.name, err)

		return
	}
	checkEvent(t, stored, seq, first)
	checkEvent(t, stored, other, second)

	if err := stream.Purge(ctx, "*"); !errors.Is(err, errSessionID) {
		t.Fatalf("purge with wildcard session ID: %v", err)
	}

	requireOK(t, stream.Purge(ctx, "one"))
	requireOK(t, stream.Purge(ctx, "one"))

	if _, err := stored.GetMsg(ctx, seq); !errors.Is(err, jetstream.ErrMsgNotFound) {
		t.Fatalf("read purged event: %v", err)
	}

	checkEvent(t, stored, other, second)
	appendEvent(t, stream, "three", 0, first)
}

func checkEvent(t *testing.T, stored jetstream.Stream, sequence uint64, data []byte) {
	t.Helper()

	msg, err := stored.GetMsg(t.Context(), sequence)
	if err != nil || msg == nil {
		t.Fatalf("read event %d: %v", sequence, err)

		return
	}

	if !bytes.Equal(msg.Data, data) {
		t.Errorf("event %d has changed", sequence)
	}
}

func appendEvent(t *testing.T, stream TranscriptStream, id string, previous uint64, data []byte) uint64 {
	t.Helper()

	seq, err := stream.Append(t.Context(), id, previous, data)
	requireOK(t, err)

	return seq
}

func openTestTranscripts(t *testing.T) Transcripts {
	t.Helper()

	bus, err := busnats.Start(t.TempDir())
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	streams, err := Open(t.Context(), bus)
	requireOK(t, err)

	return streams
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
