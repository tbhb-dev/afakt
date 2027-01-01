// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"path/filepath"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// claimedWithInput is a loop whose worker has claimed an instance with this input,
// which the server still has to send.
func claimedWithInput(
	t *testing.T, input string,
) (*delivery, *workerDisk, *workerServer, workloads.Claim) {
	t.Helper()

	dir := t.TempDir()
	server, disk := new(workerServer), new(workerDisk)
	server.dir, disk.dir = dir, dir
	server.offer.Reserved = []workloads.Offer{
		{InstanceID: loopInstanceID, Reservation: 7, Number: 12},
	}
	server.offer.Control = 12
	server.receipt.Command = []string{"sha256sum"}
	server.receipt.StdinContent = &workloads.ContentRef{
		ID: "content", Size: int64(len(input)), Digest: domain.Digest([]byte(input)),
	}

	sender := loopClaim()
	loop := workerLoop(disk, server)

	workerReport(t, loop, sender)
	workerPass(t, loop, &sender) // The intent.
	workerPass(t, loop, &sender) // The claim, whose reply is lost.

	sender.Run++
	loop = workerLoop(disk, server)

	workerReport(t, loop, sender)

	return loop, disk, server, sender
}

func stored(t *testing.T, disk *workerDisk) workerRecords {
	t.Helper()

	record, err := readWorkerRecords(filepath.Join(disk.dir, loopInstanceID))
	if err != nil {
		t.Fatal(err)
	}

	return record
}

func TestWorkerBootsOnlyWithTheWholeInput(t *testing.T) {
	t.Parallel()

	loop, disk, server, sender := claimedWithInput(t, "a prompt")
	server.inputErr = workloads.ErrInputRefused

	for range 3 {
		workerPass(t, loop, &sender)
	}

	if disk.boots != 0 || stored(t, disk).Folder.Cause != nil {
		t.Fatalf("booted without the input, or ended: %d boots, %+v", disk.boots,
			stored(t, disk).Folder)
	}

	server.inputErr, server.input = nil, []byte("a prompt")
	loop = workerLoop(disk, server)

	workerReport(t, loop, sender)
	workerPass(t, loop, &sender)

	record := stored(t, disk)
	if disk.boots != 0 || string(record.Input) != "a prompt" {
		t.Fatalf("after the fetch: %d boots, input %q", disk.boots, record.Input)
	}

	workerPass(t, loop, &sender)

	claim := server.inputClaims[len(server.inputClaims)-1]
	want := loopClaim()
	want.Run = sender.Run

	if disk.boots != 1 || claim != want || len(server.reissued) != 1 || server.reissued[0] != want {
		t.Fatalf("got %d boots, a token for %+v, and the claim %+v",
			disk.boots, server.reissued, claim)
	}
}

func TestWorkerEndsAnInstanceWhoseInputItCannotReadWhole(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]struct {
		data string
		err  error
	}{
		"cut":     {"a pro", nil},
		"changed": {"a_prompt", nil},
		"damaged": {"", workloads.ErrContentDamaged},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			loop, disk, server, sender := claimedWithInput(t, "a prompt")
			server.input, server.inputErr = []byte(answer.data), answer.err

			for range 3 {
				workerPass(t, loop, &sender)
			}

			record := stored(t, disk)
			if disk.boots != 0 || record.Folder.HasInput || record.Folder.Cause == nil ||
				record.Folder.Cause.Reason != workloads.InputReason {
				t.Fatalf("got %d boots and %+v", disk.boots, record.Folder)
			}

			// The machine never existed, so the end goes to the server with the reason.
			if server.ended.Result.Reason != workloads.InputReason {
				t.Fatalf("got the end %+v", server.ended)
			}
		})
	}
}

func TestWorkerDeletesTheInputOnceTheMachineIsGone(t *testing.T) {
	t.Parallel()

	loop, disk, server, sender := claimedWithInput(t, "a prompt")
	server.input = []byte("a prompt")

	for range 3 {
		workerPass(t, loop, &sender)
	}

	if record := stored(t, disk); disk.boots != 1 || !record.Folder.HasInput {
		t.Fatalf("while the machine runs: %d boots, %+v", disk.boots, record.Folder)
	}

	// The server has had the end. The fixture writes one file for each instance, so
	// nothing else may write it during the pass.
	record := stored(t, disk)
	record.Folder.Held, record.Folder.Gone, record.Folder.Answer = false, true, "ended"
	saveWorkerRecords(t, record)

	workerPass(t, loop, &sender)

	if record := stored(t, disk); record.Folder.HasInput || !slices.Equal(record.Input, nil) {
		t.Fatalf("the input stayed: %+v", record.Folder)
	}
}
