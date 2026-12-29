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
	"net/url"
	"regexp"
	"strconv"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Outputs stores the output of the starts that workers have claimed.
type Outputs interface {
	StoreOutput(ctx context.Context, part workload.OutputPart, body io.Reader) (
		workload.OutputAnswer, error)
}

// maxNumber is the largest run and reservation number, as in a worker's report.
const maxNumber = 1<<53 - 1

var digestSpelling = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// decodePart reads the start from the path, and the claim and the place of a part
// from the query. The names follow the worker's report. The part's bytes are the
// body.
func decodePart(start, raw string) (workload.OutputPart, bool) {
	var part workload.OutputPart

	query, once := partQueryValues(raw)
	run, hasRun := number(query.Get("run"), 1)
	reservation, hasReservation := number(query.Get("reservation"), 1)
	offset, hasOffset := number(query.Get("offset"), 0)

	var startErr, workerErr error

	part.StartID, startErr = typeid.Parse("workload_start", start)
	part.WorkerID, workerErr = typeid.Parse("worker", query.Get("id"))
	part.Run, part.Reservation = uint64(max(run, 0)), uint64(max(reservation, 0))
	part.Offset = offset
	part.Stream, part.Digest = workload.Stream(query.Get("stream")), query.Get("digest")

	return part, once && hasRun && hasReservation && hasOffset &&
		errors.Join(startErr, workerErr) == nil &&
		(part.Stream == workload.Stdout || part.Stream == workload.Stderr) &&
		digestSpelling.MatchString(part.Digest)
}

// partQueryValues says whether the query has each name once, and no other one.
func partQueryValues(raw string) (url.Values, bool) {
	query, err := url.ParseQuery(raw)
	names := []string{"id", "run", "reservation", "stream", "offset", "digest"}
	once := err == nil && len(query) == len(names)

	for _, name := range names {
		once = once && len(query[name]) == 1
	}

	return query, once
}

// number reads a decimal number from lowest to maxNumber.
func number(text string, lowest int64) (int64, bool) {
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value < lowest || value > maxNumber {
		return 0, false
	}

	return value, true
}

type outputProblem struct {
	cause        error
	status       int
	code, detail string
}

// outputProblems has the answers to the errors of a part. The first match counts.
func outputProblems() []outputProblem {
	return []outputProblem{
		{workload.ErrNotFound, http.StatusNotFound, "not-found", "no such start"},
		{
			workload.ErrOutputRefused,
			http.StatusConflict,
			"output-not-accepted",
			"this worker and run don't hold this " +
				"start's claim with this reservation, or the start has ended",
		},
		{
			workload.ErrOutputConflict,
			http.StatusConflict,
			"output-conflict",
			"the offset leaves a gap, or has other bytes",
		},
		{
			workload.ErrContentSize,
			http.StatusBadRequest,
			"content-size-mismatch",
			"the part has no bytes, or broke off",
		},
		{
			workload.ErrContentDigest,
			http.StatusBadRequest,
			"content-digest-mismatch",
			"the part doesn't have this digest",
		},
		{
			workload.ErrContentStoreFull,
			http.StatusInsufficientStorage,
			"content-store-full",
			"the store is full",
		},
		{
			workload.ErrContentStoreUnavailable,
			http.StatusServiceUnavailable,
			"content-store-unavailable",
			"try again shortly",
		},
	}
}

// output takes one part of an output stream. No log line has any of its bytes.
func output(log *slog.Logger, outputs Outputs, timeout time.Duration) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), timeout)
		defer cancel()

		control := http.NewResponseController(writer)
		_ = control.SetWriteDeadline(time.Now().Add(reportWriteLimit))

		if outputs == nil {
			refuse(ctx, log, writer, "", http.StatusServiceUnavailable, "workers-unavailable",
				"output needs a direct connection to PostgreSQL")

			return
		}

		part, valid := decodePart(req.PathValue("id"), req.URL.RawQuery)
		if !valid {
			refuse(ctx, log, writer, "", http.StatusBadRequest, "invalid-request",
				"invalid output part")

			return
		}

		answer, err := outputs.StoreOutput(ctx, part, req.Body)
		if err != nil {
			refusePart(ctx, log.With("start", part.StartID), writer, part.WorkerID, err)

			return
		}

		writer.Header().Set("Content-Type", "application/json")

		if json.MarshalWrite(writer, serverv1.WorkloadOutputAnswer{
			NextOffset: int(answer.NextOffset), Stop: answer.Stop,
		}) != nil {
			log.DebugContext(ctx, "worker disconnected")
		}
	}
}

func refusePart(
	ctx context.Context, log *slog.Logger, writer http.ResponseWriter, worker string, err error,
) {
	for _, known := range outputProblems() {
		if errors.Is(err, known.cause) {
			// The store's own errors say why, and have no bytes of the output.
			if known.status >= http.StatusInternalServerError {
				log = log.With("error", err)
			}

			refuse(ctx, log, writer, worker, known.status, known.code, known.detail)

			return
		}
	}

	refuse(ctx, log.With("error", err), writer, worker, http.StatusServiceUnavailable,
		"database-unavailable", "couldn't store the output")
}
