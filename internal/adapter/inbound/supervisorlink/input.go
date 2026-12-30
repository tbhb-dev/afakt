// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Inputs reads the inputs of the starts that workers have claimed.
type Inputs interface {
	ReadInput(ctx context.Context, request workload.InputRequest) (workload.Input, error)
}

// inputTransfers sends inputs to workers. It takes a slot for each transfer, and
// refuses one more.
type inputTransfers struct {
	log    *slog.Logger
	inputs Inputs
	slots  chan struct{}
	// limit is how long one transfer may take.
	limit time.Duration
}

func inputRoute(log *slog.Logger, inputs Inputs) http.Handler {
	return &inputTransfers{
		log: log, inputs: inputs, limit: workload.InputTransferTime,
		slots: make(chan struct{}, workload.MaxInputTransfers),
	}
}

// ServeHTTP answers with the whole input, its size and its digest in front. The
// transfer ends when the worker goes away, after the limit, and at the limit of a
// server that stops. No log line has any byte of an input.
func (t *inputTransfers) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel := context.WithTimeout(request.Context(), t.limit)
	defer cancel()

	control := http.NewResponseController(writer)
	_ = control.SetWriteDeadline(time.Now().Add(reportWriteLimit))

	if t.inputs == nil {
		refuse(ctx, t.log, writer, "", http.StatusServiceUnavailable, "workers-unavailable",
			"input needs a direct connection to PostgreSQL")

		return
	}

	claim, valid := decodeClaimQuery(request.PathValue("id"), request.URL.RawQuery)
	if !valid {
		refuse(ctx, t.log, writer, "", http.StatusBadRequest, "invalid-request",
			"invalid request about a start")

		return
	}

	select {
	case t.slots <- struct{}{}:
		defer func() { <-t.slots }()
	default:
		refuse(ctx, t.log, writer, claim.WorkerID, http.StatusServiceUnavailable,
			"input-transfers-busy", "the server sends other inputs, so try again shortly")

		return
	}

	err := t.transfer(ctx, writer, claim)

	switch {
	case err == nil:
	// The worker knows the size, so it can't take a part for the whole.
	case errors.Is(err, errBrokeOff):
		t.log.DebugContext(ctx, "no whole input for a worker", "start", claim.StartID,
			"error", err)
	default:
		refuseInput(ctx, t.log.With("start", claim.StartID), writer, claim.WorkerID, err)
	}
}

// transfer reads the input, and sends it with its size and digest in front. An
// error that isn't [errBrokeOff] comes before the first byte of the answer.
func (t *inputTransfers) transfer(
	ctx context.Context, writer http.ResponseWriter, claim worker.Claim,
) error {
	input, err := t.inputs.ReadInput(ctx, workload.InputRequest{
		StartID: claim.StartID, WorkerID: claim.WorkerID,
		Run: claim.Run, Reservation: claim.Reservation,
	})
	if err != nil {
		return err
	}

	header := writer.Header()
	header.Set("Content-Type", "application/octet-stream")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Length", strconv.Itoa(len(input.Data)))
	header.Set("Afakt-Content-Digest", input.Digest)

	return send(ctx, writer, bytes.NewReader(input.Data))
}

func refuseInput(
	ctx context.Context, log *slog.Logger, writer http.ResponseWriter, worker string, err error,
) {
	switch {
	case errors.Is(err, workload.ErrNoInput):
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, workload.ErrNotFound):
		refuse(ctx, log, writer, worker, http.StatusNotFound, "not-found", "no such start")
	case errors.Is(err, workload.ErrInputRefused):
		refuse(ctx, log, writer, worker, http.StatusConflict, "input-not-accepted",
			"this worker and run don't hold this start's claim with this reservation, "+
				"or the start has ended or has a stop")
	case errors.Is(err, workload.ErrContentDamaged):
		refuse(ctx, log.With("error", err), writer, worker, http.StatusInternalServerError,
			"input-damaged", "the stored input is missing or damaged")
	case errors.Is(err, workload.ErrContentStoreUnavailable):
		refuse(ctx, log.With("error", err), writer, worker, http.StatusServiceUnavailable,
			"content-store-unavailable", "try again shortly")
	default:
		refuse(ctx, log.With("error", err), writer, worker, http.StatusServiceUnavailable,
			"database-unavailable", "couldn't read the input")
	}
}
