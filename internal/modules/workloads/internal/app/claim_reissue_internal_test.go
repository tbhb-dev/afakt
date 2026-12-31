// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// offeredLoop is a loop with one reservation, after its first report.
func offeredLoop(t *testing.T) (*delivery, *workerDisk, *workerServer) {
	t.Helper()

	dir := t.TempDir()
	server, disk := new(workerServer), new(workerDisk)
	server.dir, disk.dir = dir, dir
	server.offer.Reserved = []workloads.Offer{
		{InstanceID: loopInstanceID, Reservation: 7, Number: 12},
	}
	server.offer.Control = 12
	server.receipt.Command = []string{startCommand}
	loop := workerLoop(disk, server)

	return loop, disk, server
}

// A worker without link.sock takes no instance with a model account: it refuses it
// before it gets an image, with a reason that a person understands.
func TestWorkerWithoutModelLinkRefusesAModelAccount(t *testing.T) {
	t.Parallel()

	for name, linked := range map[string]bool{"with link.sock": true, "without": false} {
		loop, disk, server := offeredLoop(t)
		loop.ModelLink, server.modelAccount = linked, true
		// The preparation of the images would fail the test below.
		if !linked {
			disk.prepareError = errWorkerFixture
		}

		sender := loopClaim()

		workerReport(t, loop, sender)
		workerPass(t, loop, &sender)

		found := disk.Scan(t.Context())
		if linked {
			if len(found.Instances) != 1 || server.refusal.Reason != "" {
				t.Errorf("%s: %+v, refused with %+v", name, found.Instances, server.refusal)
			}

			continue
		}

		if len(found.Instances) != 0 || server.refusal.Reason != domain.NoModelLink ||
			!strings.Contains(server.refusal.Message, "--link-socket") ||
			len([]rune(server.refusal.Message)) > domain.MaxRefusalText {
			t.Errorf("%s: %+v, refused with %+v", name, found.Instances, server.refusal)
		}
	}
}

// After the server has said that a newer run has the work, a boot that asks for a token
// leaves the worker with nothing to take, as after such a report. An instance that has
// ended doesn't.
func TestWorkerHeedsTheAnswerToReissue(t *testing.T) {
	t.Parallel()

	for name, row := range map[string]struct {
		answer error
		held   bool
	}{
		"a newer run":        {workloads.ErrRunSuperseded, true},
		"the instance ended": {workloads.ErrInstanceEnded, false},
		"no such instance":   {workloads.RefusalError{Answer: "NotFound"}, false},
		"no answer":          {errWorkerFixture, false},
	} {
		loop, _, server := offeredLoop(t)
		server.reissueErr = row.answer
		claim := loopClaim()

		_, err := loop.reissue(claim)(t.Context())
		if !errors.Is(err, row.answer) || loop.taken.holds() != row.held ||
			len(server.reissued) != 1 || server.reissued[0] != claim {
			t.Errorf("%s: %v, held %t, asked for %+v", name, err, loop.taken.holds(),
				server.reissued)
		}
	}
}
