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
			disk, start := outputFolder(t, data)
			server := new(workerServer)
			receiver := new(lostOutputReply)
			server.output = receiver.append

			sender := loopClaim()
			loop := workerLoop(disk, server)

			loop.send(t.Context(), sender, start)
			loop.work.wait()

			if server.ended.StartID != "" {
				t.Fatal("the end went out before the server acknowledged the output")
			}

			// A fresh worker knows the output files, but no upload progress.
			first := sender
			sender.Run++
			loop = workerLoop(disk, server)
			loop.send(t.Context(), sender, start)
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
		disk, start := outputFolder(t, data)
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
		loop.send(t.Context(), loopClaim(), start)
		loop.work.wait()

		if sends != 2 || !server.ended.Result.Stdout.Missing {
			t.Fatalf("after stop: sent %d parts, end %+v", sends, server.ended)
		}
	}
}

func outputFolder(t *testing.T, data []byte) (*workerDisk, workloads.Folder) {
	t.Helper()

	disk := new(workerDisk)
	disk.dir, disk.outputDir = t.TempDir(), t.TempDir()
	record := new(workerRecords)
	start := &record.Folder
	start.Dir, start.StartID = filepath.Join(disk.dir, loopStartID), loopStartID
	start.WorkloadID, start.Reservation = "workload-one", 7
	start.Gone, start.Marker, start.Claimed = true, true, true
	start.ExitCode, start.FinishedAt = new(0), time.Now()

	err := errors.Join(
		writeWorkerRecords(*record),
		os.WriteFile(filepath.Join(disk.outputDir, string(workloads.Stdout)), data, 0o600),
		os.WriteFile(filepath.Join(disk.outputDir, string(workloads.Stderr)), nil, 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	return disk, *start
}

func outputPart(claim workloads.Claim, offset int64, data []byte) workloads.OutputPart {
	return workloads.OutputPart{
		StartID:     claim.StartID,
		WorkerID:    claim.WorkerID,
		Run:         claim.Run,
		Reservation: claim.Reservation,
		Stream:      workloads.Stdout,
		Offset:      offset,
		Size:        int64(len(data)),
		Digest:      domain.Digest(data),
	}
}
