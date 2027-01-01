// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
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

	reader := bufio.NewReaderSize(
		strings.NewReader(logStdout+logStderr+logGap+logEnd),
		domain.MaxLogEntryLineBytes,
	)
	for _, want := range []struct {
		line string
		next int64
	}{{logStdout, 3}, {logStderr, 4}, {logGap, 4294967300}, {logEnd, 4294967300}} {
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

	tooMuchData := strings.Repeat("AAAA", domain.MaxLogOutputBytes/3+1)

	for name, line := range map[string]string{
		"two entries":                logStdout + logStderr,
		"negative":                   strings.Replace(logStdout, `"offset":0`, `"offset":-1`, 1),
		"duplicate":                  strings.Replace(logStdout, `"offset":0`, `"offset":0,"offset":1`, 1),
		"missing offset":             strings.Replace(logStdout, `"offset":0,`, "", 1),
		"null data":                  strings.Replace(logStdout, `"AP8K"`, "null", 1),
		"bad data":                   strings.Replace(logStdout, `"AP8K"`, `"!!!"`, 1),
		"bad stream":                 strings.Replace(logStdout, "Stdout", "stdin", 1),
		"oversized data":             strings.Replace(logStdout, "AP8K", tooMuchData, 1),
		"no leftRunning":             strings.Replace(logEnd, `,"leftRunning":false`, "", 1),
		"bad end":                    strings.Replace(logEnd, "Exited", "Stopped", 1),
		"bad gap":                    strings.Replace(logGap, "Dropped", "Other", 1),
		"start with bytes":           strings.Replace(logEnd, "Exited", "NotStarted", 1),
		"bad stderr":                 strings.Replace(logGap, `"stderrSize":2`, `"stderrSize":4294967297`, 1),
		"bad PassedOn":               strings.Replace(logGap, "Dropped", "PassedOn", 1),
		"duplicate midLine":          strings.Replace(logGap, `"Stdout"`, `"Stdout","Stdout"`, 1),
		"empty data":                 strings.Replace(logStdout, `"AP8K"`, `""`, 1),
		"wrong type":                 strings.Replace(logEnd, `"End"`, `false`, 1),
		"unknown type":               strings.Replace(logEnd, "End", "Other", 1),
		"overlong":                   strings.Repeat(" ", domain.MaxLogEntryLineBytes) + logEnd,
		"left running without start": `{"type":"End","offset":0,"reason":"NotStarted","leftRunning":true}` + "\n",
		"empty gap":                  strings.Replace(logGap, "4294967296", "0", 1),
		"negative stderr":            strings.Replace(logGap, `"stderrSize":2`, `"stderrSize":-1`, 1),
		"bad first stream":           strings.Replace(logGap, `"Stdout"`, `"stdin","Stderr"`, 1),
	} {
		_, err := domain.DecodeLogEntry([]byte(line))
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
	for _, line := range []string{
		logStdout, logStderr, logGap, logEnd, "{",
		strings.Replace(logGap, "Dropped", "NotWritten", 1),
		`{"type":"Gap","offset":0,"reason":"Removed","size":2,"stderrSize":1,"midLine":["Stdout","Stderr"]}` + "\n",
		`{"type":"Gap","offset":0,"reason":"PassedOn","size":9223372036854775807,"stderrSize":0,"midLine":[]}` + "\n",
		`{"type":"End","offset":0,"reason":"NotStarted","leftRunning":false}` + "\n",
		strings.Replace(logEnd, "Exited", "GuestLost", 1),
		strings.Replace(logEnd, "Exited", "SupervisorLost", 1),
		strings.Replace(logEnd, "Exited", "WorkerLost", 1),
	} {
		f.Add([]byte(line))
	}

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
