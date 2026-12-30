// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// A worker's claim, report and result have values of the API, and the server's words go
// to the database.
func TestWorkerRequestValues(t *testing.T) {
	t.Parallel()

	// The exhaustive linter refuses the map without every phase.
	for phase, value := range map[worker.Phase]serverv1.WorkerReportStartPhase{
		worker.Preparing: "Preparing", worker.Starting: "Starting",
		worker.Running: "Running", worker.Ending: "Ending",
	} {
		starts, err := decodeStarts(&[]serverv1.WorkerReportStart{{
			Id: "workload_start_01kc000000e008000000000002", Reservation: 1, Phase: value,
			Progress: nil, StartedAt: nil,
		}})
		if err != nil || !value.Valid() || len(starts) != 1 || starts[0].Phase != phase {
			t.Errorf("%s: got %+v, %v", value, starts, err)
		}
	}

	for word, value := range map[string]string{
		worker.DeadlineReason: "DeadlineExceeded", worker.StoppedReason: "Stopped",
		worker.LostReason: "Lost", worker.ImageNotFound: "ImageNotFound",
		worker.ImageInvalid: "ImageInvalid", worker.DiskFull: "DiskFull",
		worker.RegistryUnreachable: "RegistryUnreachable",
		worker.ImageElsewhere:      "ImageInAnotherCache",
		worker.PreparationFailed:   "PreparationFailed",
	} {
		got, err := reasonWord(value)
		if err != nil || got != word {
			t.Errorf("%s: got %q, %v", value, got, err)
		}
	}
}

// The server's answers to a worker have values again.
func TestWorkerAnswerValues(t *testing.T) {
	t.Parallel()

	for word, value := range map[string]serverv1.StartDispositionOutcome{
		worker.Succeeded: "Succeeded", worker.Failed: "Failed",
		worker.Stopped: "Stopped", worker.Lost: "Lost",
	} {
		var answer worker.ClaimAnswer

		answer.Ended = &worker.Disposition{Outcome: word, Reason: ""}
		ended := encodeClaim(answer).Ended

		if ended == nil || ended.Outcome != value || !value.Valid() {
			t.Errorf("%s: got %+v", word, ended)
		}
	}

	for word, value := range map[string]string{
		worker.RequestedStop: "UserRequest", worker.UnknownStart: "Unknown",
		worker.DeadlineReason: "DeadlineExceeded",
	} {
		answer := encodeAnswer(worker.Answer{Replaced: false, Control: 1, Stops: []worker.Stop{
			{StartID: "", Reservation: 1, Number: 1, Reason: word, Grace: 0, Unknown: false},
		}})
		if answer.Stops == nil || (*answer.Stops)[0].Reason != value {
			t.Errorf("%s: got %+v", word, answer)
		}
	}
}
