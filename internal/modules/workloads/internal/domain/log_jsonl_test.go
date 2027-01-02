// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	logStdout = `{"type":"Output","offset":0,"stream":"Stdout","time":"2027-01-01T00:00:00Z","data":"AP8K"}` + "\n"
	logStderr = `{"type":"Output","offset":3,"stream":"Stderr","time":"2027-01-01T00:00:00Z","data":"IQ=="}` + "\n"
	logGap    = `{"type":"Gap","offset":4,"reason":"Dropped","size":4294967296,"stderrSize":2,"midLine":["Stdout"]}` + "\n"
	logEnd    = `{"type":"End","offset":4294967300,"reason":"Exited","leftRunning":false}` + "\n"
)

func TestReadLogEntries(t *testing.T) {
	t.Parallel()

	const fullOffset, fullSize = 4294967300, 32768
	data := bytes.Repeat([]byte{0, 255}, fullSize/2)
	full := domain.LogOutput{Stream: domain.LogStdout, Time: time.Unix(0, 0).UTC(), Data: data}
	line, err := domain.EncodeLogEntry(domain.LogEntry{Offset: fullOffset, Body: full})
	if err != nil {
		t.Fatal(err)
	}
	end := strings.Replace(logEnd, "4294967300", "4295000068", 1)
	reader := bufio.NewReaderSize(
		strings.NewReader(logStdout+logStderr+logGap+string(line)+end),
		domain.MaxLogEntryLineBytes,
	)
	for _, want := range []struct {
		line string
		next int64
	}{
		{logStdout, 3}, {logStderr, 4}, {logGap, fullOffset}, {string(line), fullOffset + fullSize}, {end, fullOffset + fullSize},
	} {
		entry, err := domain.ReadLogEntry(reader)
		if err != nil {
			t.Fatal(err)
		}

		next, err := entry.NextOffset()
		if err != nil || next != want.next {
			t.Fatalf("next offset = %d, %v; want %d", next, err, want.next)
		}

		encoded, err := domain.EncodeLogEntry(entry)
		if err != nil || string(encoded) != want.line {
			t.Fatalf("encoded entry = %q, %v; want %q", encoded, err, want.line)
		}
	}
}

func TestLogEntryRejectsInvalidLines(t *testing.T) {
	t.Parallel()

	fixture, err := os.ReadFile("testdata/log-invalid.txt")
	if err != nil {
		t.Fatal(err)
	}

	tooMuchData := strings.Repeat("AAAA", domain.MaxLogOutputBytes/3+1)
	cases := append(strings.Split(strings.TrimSuffix(string(fixture), "\n"), "\n"),
		"two entries\t"+logStdout+logStderr,
		"oversized data\t"+strings.Replace(logStdout, "AP8K", tooMuchData, 1),
		"overlong\t"+strings.Repeat(" ", domain.MaxLogEntryLineBytes)+logEnd,
	)
	for _, example := range cases {
		name, line, ok := strings.Cut(example, "\t")
		if !ok {
			t.Fatalf("missing case name in %q", example)
		}
		_, err := domain.DecodeLogEntry([]byte(strings.TrimSuffix(line, "\n") + "\n"))
		if !errors.Is(err, domain.ErrInvalidLogEntry) &&
			!errors.Is(err, domain.ErrLogEntryTooLong) {
			t.Errorf("%s: decode returned %v", name, err)
		}
	}
}

func TestReadLogEntryFraming(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		line string
		err  error
	}{
		{"", io.EOF},
		{strings.TrimSuffix(logEnd, "\n"), io.ErrUnexpectedEOF},
		{strings.Repeat(" ", domain.MaxLogEntryLineBytes) + logEnd, domain.ErrLogEntryTooLong},
	} {
		reader := bufio.NewReaderSize(strings.NewReader(test.line), domain.MaxLogEntryLineBytes)

		_, err := domain.ReadLogEntry(reader)
		if !errors.Is(err, test.err) {
			t.Fatalf("read returned %v, want %v", err, test.err)
		}
	}
}

func TestLogEndState(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		end   domain.LogEndReason
		gap   domain.LogGapReason
		state domain.LogState
	}{
		{domain.LogExited, domain.LogDropped, domain.LogIncomplete},
		{domain.LogExited, domain.LogNotWritten, domain.LogIncomplete},
		{domain.LogExited, domain.LogDeleted, domain.LogComplete},
		{domain.LogNotStarted, "", domain.LogComplete},
		{domain.LogGuestLost, "", domain.LogIncomplete},
	} {
		end := domain.LogEnd{Reason: test.end, LeftRunning: false}
		if got := end.LogStateAfterEnd(test.gap.Lost()); got != test.state {
			t.Fatalf("state after %s and %s = %s, want %s", test.gap, test.end, got, test.state)
		}
	}
}

func TestEncodeRefusesInvalidBodies(t *testing.T) {
	t.Parallel()

	invalidTime := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, entry := range []domain.LogEntry{
		{Offset: 0, Body: nil},
		{Offset: math.MaxInt64, Body: domain.LogGap{Reason: domain.LogDeleted, Size: 1, StderrSize: 0, MidLine: nil}},
		{Offset: 0, Body: domain.LogOutput{Stream: domain.LogStdout, Time: invalidTime, Data: []byte{0}}},
	} {
		_, err := domain.EncodeLogEntry(entry)
		if !errors.Is(err, domain.ErrInvalidLogEntry) {
			t.Fatalf("encode returned %v", err)
		}
	}

	_, err := (domain.LogEntry{Offset: 0, Body: nil}).NextOffset()
	if !errors.Is(err, domain.ErrInvalidLogEntry) {
		t.Fatalf("an entry without a body returned %v", err)
	}
}

func FuzzDecodeLogEntry(f *testing.F) {
	f.Fuzz(func(t *testing.T, line []byte) {
		entry, err := domain.DecodeLogEntry(line)
		if err != nil {
			return
		}

		encoded, err := domain.EncodeLogEntry(entry)
		if err != nil {
			t.Fatal(err)
		}

		recovered, err := domain.DecodeLogEntry(encoded)
		if err != nil {
			t.Fatal(err)
		}

		again, err := domain.EncodeLogEntry(recovered)
		if err != nil || !bytes.Equal(encoded, again) {
			t.Fatalf("encoded log entry changed after a round trip: %v", err)
		}
	})
}
