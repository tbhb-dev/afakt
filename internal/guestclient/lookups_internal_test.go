// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"

	"pgregory.net/rapid"
)

// framed is a message after its length, as the guest sends it.
func framed(size int) []byte {
	//nolint:gosec // A test's size, at most 65535.
	made := binary.BigEndian.AppendUint16(nil, uint16(size))

	return append(made, bytes.Repeat([]byte{'q'}, size)...)
}

// lookupsOf reads the guest's lookups, which arrive in these pieces.
func lookupsOf(cut []string) (*Lookups, *Session, func()) {
	host, guest := net.Pipe()

	session := new(Session)
	session.raw, session.done = host, make(chan struct{})

	reader := &frames{exchange: new(exchange), ready: nil}
	reader.session, reader.body = session, &parts{cut}
	reader.cancel = func(error) {}

	upload := new(Upload)
	upload.answer = reader

	return &Lookups{upload: upload}, session, func() { _ = guest.Close() }
}

// Safety: the host gets only whole queries of 12 to 4096 bytes, however the guest's stream is cut. A query of
// another size ends the session before its bytes are read, and so does a stream that ends inside one.
func TestOnlyWholeQueriesOfAnAllowedSize(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		sizes := rapid.SliceOfN(rapid.SampledFrom([]int{
			0, 1, minQuery - 1, minQuery, 100, maxQuery, maxQuery + 1, 65535,
		}), 0, 4).Draw(trial, "sizes")

		var stream []byte

		for _, size := range sizes {
			stream = append(stream, framed(size)...)
		}

		// The last message can break off anywhere.
		if len(stream) > 0 && rapid.Bool().Draw(trial, "cut off") {
			stream = stream[:rapid.IntRange(0, len(stream)).Draw(trial, "end")]
		}

		lookups, session, end := lookupsOf(pieces(trial, string(stream)))
		defer end()

		taken := takeQueries(trial, lookups, session)
		want, clean := wholeQueries(sizes, len(stream))

		if taken.count != want || errors.Is(taken.err, io.EOF) != clean ||
			errors.Is(session.Err(), ErrViolation) == clean {
			trial.Fatalf(
				"got %d queries and %v, want %d and %t",
				taken.count,
				taken.err,
				want,
				clean,
			)
		}
	})
}

type queriesTaken struct {
	count int
	err   error
}

// takeQueries reads queries until an error, and fails for one of a size that isn't allowed.
func takeQueries(trial *rapid.T, lookups *Lookups, session *Session) queriesTaken {
	var made queriesTaken

	for {
		query, err := lookups.Next()
		if err != nil {
			made.err = err

			return made
		}

		if len(query) < minQuery || len(query) > maxQuery || session.Err() != nil {
			trial.Fatalf("got a query of %d bytes", len(query))
		}

		made.count++
	}
}

// wholeQueries is how many queries a reader of the first length bytes may take, and whether the stream ends cleanly.
func wholeQueries(sizes []int, length int) (int, bool) {
	count, taken := 0, 0

	for _, size := range sizes {
		switch {
		case taken == length:
			return count, true
		case length-taken < 2 || size < minQuery || size > maxQuery || length-taken < 2+size:
			return count, false
		}

		taken += 2 + size
		count++
	}

	return count, true
}

// An answer that no DNS message can be is refused before anything of it is sent.
func TestAnAnswerOverADNSMessageIsRefused(t *testing.T) {
	t.Parallel()

	err := (&Lookups{upload: new(Upload)}).Answer(make([]byte, 1<<16))
	if !errors.Is(err, errAnswer) {
		t.Errorf("got %v", err)
	}
}
