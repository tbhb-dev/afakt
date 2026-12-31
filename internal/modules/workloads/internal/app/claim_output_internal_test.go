// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Safety: even a recovered upload sends identical parts of at most 128 KiB,
// and the server gets the bytes before the worker reports the end.
func TestWorkerSendsOutputInParts(t *testing.T) {
	t.Parallel()

	const maxBytes = 131072

	rapid.Check(t, func(rt *rapid.T) {
		tail := rapid.IntRange(1, maxBytes).Draw(rt, "last part size")

		synctest.Test(t, func(t *testing.T) {
			data := append(bytes.Repeat([]byte{'a'}, maxBytes), bytes.Repeat([]byte{'b'}, tail)...)
			disk, instance := outputFolder(t, data)
			server := new(workerServer)
			receiver := new(lostOutputReply)
			server.output = receiver.append

			sender := loopClaim()
			loop := workerLoop(disk, server)

			loop.send(t.Context(), sender, instance)
			loop.work.wait()

			if server.ended.InstanceID != "" {
				t.Fatal("the end went out before the server acknowledged the output")
			}

			// A fresh worker knows the output files, but no upload progress.
			first := sender
			sender.Run++
			loop = workerLoop(disk, server)
			loop.send(t.Context(), sender, instance)
			loop.work.wait()

			want := []workloads.OutputPart{
				outputPart(first, 0, data[:maxBytes]),
				outputPart(sender, 0, data[:maxBytes]),
				outputPart(sender, maxBytes, data[maxBytes:]),
			}
			result := server.ended.Result
			wantOutput := workloads.ResultStream{Size: int64(len(data)), Missing: false}

			var empty workloads.ResultStream

			if !slices.Equal(receiver.parts, want) || !bytes.Equal(receiver.stored, data) ||
				server.ended.Run != sender.Run || result.Stdout != wantOutput || result.Stderr != empty {
				t.Fatalf("parts %+v, stored %d/%d bytes, result %+v",
					receiver.parts, len(receiver.stored), len(data), result)
			}
		})
	})
}

// Safety: the supervisor's record says whether the output is whole, not the
// outcome. A command that the host ended has all its output, and an instance
// without an exit status misses some.
func TestWorkerJudgesOutputByTheRecordedExit(t *testing.T) {
	t.Parallel()

	finished := time.Unix(200, 0)

	for _, test := range []struct {
		name, cause string
		exitCode    *int
		finishedAt  time.Time
		missing     bool
	}{
		{"stopped", workloads.StoppedReason, new(143), finished, false},
		{"past its deadline", workloads.DeadlineReason, new(137), finished, false},
		{"past its time to live", workloads.ExpiredReason, new(0), finished, false},
		{"lost with its worker", "", nil, finished, true},
		{"lost without a record", "", nil, time.Time{}, true},
		{"stopped without a record", workloads.StoppedReason, nil, time.Time{}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			data := []byte("printed before the end\n")
			disk, instance := outputFolder(t, data)
			instance.ExitCode, instance.StartedAt = test.exitCode, time.Unix(100, 0)
			instance.FinishedAt = test.finishedAt

			if test.cause != "" {
				instance.Cause = &workloads.Cause{
					At:     time.Unix(150, 0),
					Reason: test.cause,
					Grace:  0,
				}
			}

			var record workerRecords

			record.Folder = instance
			saveWorkerRecords(t, record)

			server := new(workerServer)
			receiver := new(lostOutputReply)
			receiver.parts = make([]workloads.OutputPart, 1) // No reply gets lost.
			server.output = receiver.append

			loop := workerLoop(disk, server)
			loop.send(t.Context(), loopClaim(), instance)
			loop.work.wait()

			result := server.ended.Result
			stdout := workloads.ResultStream{Size: int64(len(data)), Missing: test.missing}
			stderr := workloads.ResultStream{Size: 0, Missing: test.missing}

			if !bytes.Equal(receiver.stored, data) || result.Stdout != stdout ||
				result.Stderr != stderr {
				t.Errorf("stored %q, result %+v", receiver.stored, result)
			}
		})
	}
}

type lostOutputReply struct {
	parts  []workloads.OutputPart
	stored []byte
}

func (s *lostOutputReply) append(
	part workloads.OutputPart,
	body io.Reader,
) (workloads.OutputAnswer, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return workloads.OutputAnswer{}, errors.Join(err)
	}

	s.parts = append(s.parts, part)
	if part.Offset == int64(len(s.stored)) {
		s.stored = append(s.stored, data...)
	}

	if len(s.parts) == 1 {
		return workloads.OutputAnswer{}, errLostReply
	}

	return workloads.OutputAnswer{NextOffset: part.Offset + int64(len(data)), Stop: false}, nil
}

func TestWorkerOutputStops(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte{'a'}, 3*domain.MaxOutputPartSize)

	for _, failure := range []error{nil, workloads.ErrOutputRefused} {
		disk, instance := outputFolder(t, data)
		server := new(workerServer)

		var sends int

		server.output = func(part workloads.OutputPart, _ io.Reader) (workloads.OutputAnswer, error) {
			sends++
			if sends == 1 {
				return workloads.OutputAnswer{NextOffset: part.Size, Stop: false}, nil
			}

			return workloads.OutputAnswer{NextOffset: part.Offset, Stop: true}, failure
		}

		loop := workerLoop(disk, server)
		loop.send(t.Context(), loopClaim(), instance)
		loop.work.wait()

		if sends != 2 || !server.ended.Result.Stdout.Missing {
			t.Fatalf("after stop: sent %d parts, end %+v", sends, server.ended)
		}
	}
}

// Safety: even if the server would accept more, an upload stays within the
// per-part, per-stream and per-instance limits and reports any omitted tail.
func TestWorkerOutputLimits(t *testing.T) {
	t.Parallel()

	const (
		maxStream   = 8 << 20
		maxInstance = 12 << 20
	)

	for _, test := range []struct {
		name                   string
		stdout, stderr         int64
		wantStdout, wantStderr int64
	}{
		{"stdout limit", maxStream + 1, 1, maxStream, 1},
		{"stderr limit", 0, maxStream + 1, 0, maxStream},
		{"combined limit", maxStream - 1, maxStream, maxStream - 1, maxInstance - maxStream + 1},
		{"exact limits", maxStream, maxInstance - maxStream, maxStream, maxInstance - maxStream},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			wantStdout := workloads.ResultStream{
				Size: test.wantStdout, Missing: test.stdout > test.wantStdout,
			}
			wantStderr := workloads.ResultStream{
				Size: test.wantStderr, Missing: test.stderr > test.wantStderr,
			}
			checkOutputLimits(t, test.stdout, test.stderr, wantStdout, wantStderr)
		})
	}
}

func checkOutputLimits(
	t *testing.T,
	stdout, stderr int64,
	wantStdout, wantStderr workloads.ResultStream,
) {
	t.Helper()

	const maxPart = 131072

	disk, instance := outputFolder(t, nil)

	err := errors.Join(
		os.Truncate(filepath.Join(disk.outputDir, string(workloads.Stdout)), stdout),
		os.Truncate(filepath.Join(disk.outputDir, string(workloads.Stderr)), stderr),
	)
	if err != nil {
		t.Fatal(err)
	}

	server := new(workerServer)
	parts, sizes := make(map[workloads.Stream]int), make(map[workloads.Stream]int64)
	server.output = func(part workloads.OutputPart, body io.Reader) (workloads.OutputAnswer, error) {
		count, err := io.Copy(io.Discard, body)
		if count != part.Size || count < 1 || count > maxPart || part.Offset != sizes[part.Stream] {
			t.Errorf("invalid part %+v with %d bytes", part, count)
		}

		parts[part.Stream]++
		sizes[part.Stream] += count

		return workloads.OutputAnswer{
			NextOffset: part.Offset + count,
			Stop:       false,
		}, errors.Join(
			err,
		)
	}

	var result workloads.Result

	err = workerLoop(disk, server).sendOutput(t.Context(), loopClaim(), instance, &result)
	if err != nil {
		t.Fatal(err)
	}

	checkSentStream(t, result.Stdout, wantStdout, parts[workloads.Stdout], sizes[workloads.Stdout])
	checkSentStream(t, result.Stderr, wantStderr, parts[workloads.Stderr], sizes[workloads.Stderr])
}

func checkSentStream(t *testing.T, reported, want workloads.ResultStream, parts int, size int64) {
	t.Helper()

	const maxParts = 320
	if parts > maxParts || size != want.Size || reported != want {
		t.Errorf("sent %d bytes in %d parts, reported %+v, want %+v", size, parts, reported, want)
	}
}

func outputFolder(t *testing.T, data []byte) (*workerDisk, workloads.Folder) {
	t.Helper()

	disk := new(workerDisk)
	disk.dir, disk.outputDir = t.TempDir(), t.TempDir()
	record := new(workerRecords)
	instance := &record.Folder
	instance.Dir, instance.InstanceID = filepath.Join(disk.dir, loopInstanceID), loopInstanceID
	instance.WorkloadID, instance.Reservation = "workload-one", 7
	instance.Gone, instance.Marker, instance.Claimed = true, true, true
	instance.ExitCode, instance.FinishedAt = new(0), time.Now()

	err := errors.Join(
		writeWorkerRecords(*record),
		os.WriteFile(filepath.Join(disk.outputDir, string(workloads.Stdout)), data, 0o600),
		os.WriteFile(filepath.Join(disk.outputDir, string(workloads.Stderr)), nil, 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	return disk, *instance
}

func outputPart(claim workloads.Claim, offset int64, data []byte) workloads.OutputPart {
	return workloads.OutputPart{
		InstanceID:  claim.InstanceID,
		WorkerID:    claim.WorkerID,
		Run:         claim.Run,
		Reservation: claim.Reservation,
		Stream:      workloads.Stdout,
		Offset:      offset,
		Size:        int64(len(data)),
		Digest:      domain.Digest(data),
	}
}
