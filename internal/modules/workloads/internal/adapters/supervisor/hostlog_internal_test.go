// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"errors"
	"io"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

func TestHostLogReplay(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	_, err := NewHostLog(dir, false)
	if !errors.Is(err, errHostLogUnmarked) {
		t.Fatalf("before the mark: %v", err)
	}

	_, err = OpenHostLogReader(dir, 0)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("log before the mark: %v", err)
	}

	synctest.Test(t, func(t *testing.T) { writeTestHostLog(t, dir) })

	replay, err := OpenHostLogReader(dir, 2)
	if replay == nil {
		t.Fatal(err)

		return
	}

	for _, offset := range []int64{2, 3, 8} {
		entry, err := replay.Next()
		hostLogOK(t, err)

		if entry.Offset != offset {
			t.Fatalf("resumed offset = %d, want %d", entry.Offset, offset)
		}
	}

	_, err = replay.Next()
	if !errors.Is(err, io.EOF) {
		t.Fatalf("after End: %v", err)
	}

	hostLogOK(t, replay.Close())
}

func writeTestHostLog(t *testing.T, dir string) {
	t.Helper()

	log, err := NewHostLog(dir, true)
	if log == nil {
		t.Fatal(err)

		return
	}

	arrival := time.Now()

	hostLogOK(t, log.Output(domain.LogStdout, []byte("a")))
	time.Sleep(hostLogWindow / 2)
	hostLogOK(t, log.Output(domain.LogStdout, []byte("b")))
	time.Sleep(hostLogWindow / 2)
	synctest.Wait()

	live, err := OpenHostLogReader(dir, 0)
	if live == nil {
		t.Fatal(err)

		return
	}

	first, err := live.Next()
	hostLogOK(t, err)

	got, ok := first.Body.(domain.LogOutput)
	if !ok || first.Offset != 0 || got.Stream != domain.LogStdout ||
		string(got.Data) != "ab" || !got.Time.Equal(arrival) {
		t.Fatalf("joined output = %+v", first)
	}

	hostLogOK(t, live.Close())
	hostLogOK(t, log.Output(domain.LogStderr, []byte("!")))
	hostLogOK(t, log.Gap(domain.LogGap{
		Reason:     domain.LogDropped,
		Size:       5,
		StderrSize: 2,
		MidLine:    []domain.LogStream{domain.LogStdout},
	}))

	end := domain.LogEnd{Reason: domain.LogExited, LeftRunning: false}

	err = log.End(end, 7)
	if !errors.Is(err, domain.ErrInvalidLogEntry) {
		t.Fatalf("wrong size: %v", err)
	}

	_, err = log.Flush()
	hostLogOK(t, err)

	hostLogOK(t, log.End(end, 8))
	hostLogOK(t, log.Close())
}

func TestHostLogTornWrite(t *testing.T) {
	t.Parallel()

	const shortAppend = "--host-log-short-append"

	args := os.Args
	if len(args) > 2 && args[len(args)-2] == shortAppend {
		writeTornHostLog(t, args[len(args)-1])
		os.Exit(1)
	}

	dir := t.TempDir()
	self, err := os.Executable()
	hostLogOK(t, err)

	selection := "-test.run=^" + t.Name() + "$"
	testutil.FailTestProgram(t, "", self, selection, "--", shortAppend, dir)

	reader, err := OpenHostLogReader(dir, 0)
	if reader == nil {
		t.Fatal(err)

		return
	}

	entry, err := reader.Next()
	hostLogOK(t, err)

	output, ok := entry.Body.(domain.LogOutput)
	if !ok || entry.Offset != 0 || string(output.Data) != "saved" {
		t.Fatalf("recovered output = %+v", entry)
	}

	_, err = reader.Next()
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("torn End: %v", err)
	}

	hostLogOK(t, reader.Close())
}

func writeTornHostLog(t *testing.T, dir string) {
	t.Helper()

	log, err := NewHostLog(dir, true)
	if log == nil {
		t.Fatal(err)

		return
	}

	hostLogOK(t, log.Output(domain.LogStdout, []byte("saved")))

	offset, err := log.Flush()
	hostLogOK(t, err)

	line, err := domain.EncodeLogEntry(domain.LogEntry{
		Offset: offset, Body: domain.LogEnd{Reason: domain.LogExited, LeftRunning: false},
	})
	if line == nil {
		t.Fatal(err)

		return
	}

	// Leave a short append and exit before the record's newline reaches the file.
	_, err = log.file.Write(line[:len(line)/2])
	hostLogOK(t, err)
}

func hostLogOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
