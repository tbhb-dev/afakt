// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

var errResult = errors.New("invalid result")

// maxReason is how many characters a reason has at most as the database keeps it.
const maxReason = 63

// reasonWord returns a worker's reason as the database keeps it. That form has the
// hyphens that the API leaves out, so it can be too long although the value isn't.
func reasonWord(value string) (string, error) {
	word, err := serverv1.Word(value)
	if err == nil && len(word) > maxReason {
		err = errResult
	}

	return word, errors.Join(err)
}

// claimRoute takes one message about a claimed start, of at most reportLimit
// bytes. The message names the worker, its run and the reservation. A repeated
// or late one gets the same answer as the first.
type claimRoute struct {
	log     *slog.Logger
	timeout time.Duration
	// refused is the code of the answer to a sender without the claim.
	refused string
}

// serve decodes a message with take, and applies it with the call that take
// returns. take returns no call for a message that it refuses.
func (r claimRoute) serve(
	ready bool,
	take func(start string, checker *wirecheck.Checker, raw []byte) (
		worker.Claim, func(context.Context) (any, error)),
) http.HandlerFunc {
	checker, setup := wirecheck.New(serverv1.Schemas)

	return func(writer http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), r.timeout)
		defer cancel()

		control := http.NewResponseController(writer)
		_ = control.SetWriteDeadline(time.Now().Add(reportWriteLimit))

		if !ready || setup != nil {
			refuse(ctx, r.log, writer, "", http.StatusServiceUnavailable, "WorkersUnavailable",
				"this needs a direct connection to PostgreSQL")

			return
		}

		raw, readErr := io.ReadAll(io.LimitReader(req.Body, reportLimit+1))
		claim, apply := take(req.PathValue("id"), checker.Within(reportLimit), raw)

		if readErr != nil || apply == nil {
			refuse(ctx, r.log, writer, claim.WorkerID, http.StatusBadRequest, "InvalidRequest",
				"invalid message about a start")

			return
		}

		answer, err := apply(ctx)
		if err != nil {
			r.refuseClaim(ctx, writer, claim, err)

			return
		}

		writer.Header().Set("Content-Type", "application/json")

		if json.MarshalWrite(writer, answer) != nil {
			r.log.DebugContext(ctx, "worker disconnected")
		}
	}
}

func (r claimRoute) refuseClaim(
	ctx context.Context, writer http.ResponseWriter, claim worker.Claim, err error,
) {
	log := r.log.With("start", claim.StartID)

	switch {
	case errors.Is(err, workload.ErrNotFound):
		refuse(ctx, log, writer, claim.WorkerID, http.StatusNotFound, "NotFound",
			"no such start")
	case errors.Is(err, worker.ErrClaimRefused):
		refuse(ctx, log, writer, claim.WorkerID, http.StatusConflict, r.refused,
			"this worker and run don't hold this start's claim with this reservation")
	default:
		refuse(ctx, log.With("error", err), writer, claim.WorkerID,
			http.StatusServiceUnavailable, "DatabaseUnavailable", "couldn't save the message")
	}
}

// outcome takes how the main process of a claimed start ended.
func outcome(log *slog.Logger, starts workers.Starts, timeout time.Duration) http.HandlerFunc {
	route := claimRoute{log: log, timeout: timeout, refused: "OutcomeNotAccepted"}

	return route.serve(starts != nil, func(start string, checker *wirecheck.Checker, raw []byte) (
		worker.Claim, func(context.Context) (any, error),
	) {
		report, valid := decodeOutcome(start, checker, raw)
		if !valid {
			return report.Claim, nil
		}

		return report.Claim, func(ctx context.Context) (any, error) {
			return serverv1.StartReportAnswer{}, starts.RecordOutcome(ctx, report)
		}
	})
}

func decodeOutcome(
	start string, checker *wirecheck.Checker, raw []byte,
) (worker.OutcomeReport, bool) {
	var report worker.OutcomeReport

	msg, err := wirecheck.Decode[serverv1.StartOutcomeReport](checker, "StartOutcomeReport", raw)
	if err != nil {
		return report, false
	}

	var claimErr, resultErr error

	report.Claim, claimErr = decodeClaim(start, msg.Id, msg.Run, msg.Reservation)
	report.Result, resultErr = decodeResult(msg.Result)

	return report, errors.Join(claimErr, resultErr) == nil
}

// end takes the end of a claimed start, after its virtual machine is gone.
func end(log *slog.Logger, starts workers.Starts, timeout time.Duration) http.HandlerFunc {
	route := claimRoute{log: log, timeout: timeout, refused: "EndNotAccepted"}

	return route.serve(starts != nil, func(start string, checker *wirecheck.Checker, raw []byte) (
		worker.Claim, func(context.Context) (any, error),
	) {
		report, valid := decodeEnd(start, checker, raw)
		if !valid {
			return report.Claim, nil
		}

		return report.Claim, func(ctx context.Context) (any, error) {
			return serverv1.StartReportAnswer{}, starts.ConfirmEnd(ctx, report)
		}
	})
}

func decodeEnd(start string, checker *wirecheck.Checker, raw []byte) (worker.EndReport, bool) {
	var report worker.EndReport

	msg, err := wirecheck.Decode[serverv1.StartEndReport](checker, "StartEndReport", raw)
	if err != nil {
		return report, false
	}

	var claimErr, resultErr error

	report.Claim, claimErr = decodeClaim(start, msg.Id, msg.Run, msg.Reservation)
	report.Result, resultErr = decodeResult(msg.Result)
	report.CreationMarker = msg.CreationMarker

	return report, errors.Join(claimErr, resultErr) == nil
}

func decodeClaim(start, sender string, run, reservation int) (worker.Claim, error) {
	startID, startErr := typeid.Parse("workload_start", start)
	workerID, workerErr := typeid.Parse("worker", sender)

	return worker.Claim{
		StartID: startID, WorkerID: workerID,
		Run: uint64(max(run, 0)), Reservation: uint64(max(reservation, 0)),
	}, errors.Join(startErr, workerErr)
}

// decodeResult reads a result with an exit code or a reason, and an end of the
// main process only with its start.
func decodeResult(msg serverv1.StartResult) (worker.Result, error) {
	var startedErr, finishedErr, reasonErr error

	result := worker.Result{
		ExitCode: msg.ExitCode, Reason: "",
		StartedAt: time.Time{}, FinishedAt: time.Time{},
		Stdout: worker.ResultStream{Size: int64(msg.Stdout.Size), Missing: msg.Stdout.Missing},
		Stderr: worker.ResultStream{Size: int64(msg.Stderr.Size), Missing: msg.Stderr.Missing},
	}
	if msg.Reason != nil {
		result.Reason, reasonErr = reasonWord(*msg.Reason)
	}

	result.StartedAt, startedErr = decodeTime(msg.StartedAt)
	result.FinishedAt, finishedErr = decodeTime(msg.FinishedAt)

	err := errors.Join(startedErr, finishedErr, reasonErr)
	if result.ExitCode == nil && result.Reason == "" ||
		result.StartedAt.IsZero() && !result.FinishedAt.IsZero() {
		err = errors.Join(err, errResult)
	}

	return result, err
}
