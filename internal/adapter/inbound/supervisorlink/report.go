// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	reportLimit      = 64 << 10
	reportWriteLimit = 15 * time.Second
	// answerReadLimit is what the write limit leaves after the wait.
	answerReadLimit = 4 * time.Second
)

// saveGuard keeps calls into the database apart from the end of the listener.
type saveGuard struct {
	sync.RWMutex

	accepting bool
}

// close waits for the calls that hold the guard, and lets no other one start.
func (g *saveGuard) close() {
	g.Lock()
	g.accepting = false
	g.Unlock()
}

// answer waits, and then reads what to say to a saved report. The wait can use up
// the request's own time, so the read has a limit of its own. A listener that
// stops reads no more, and answers with nothing. It fails with worker.ErrRemoved
// if somebody removed the worker while the report was open.
func (g *saveGuard) answer(
	request context.Context, service *workers.Service, report worker.Report, wait func() bool,
) (worker.Answer, error) {
	var nothing worker.Answer

	if wait() {
		return nothing, worker.ErrRemoved
	}

	ctx, cancel := context.WithTimeout(request, answerReadLimit)
	defer cancel()

	g.RLock()
	defer g.RUnlock()

	if !g.accepting || request.Err() != nil {
		return nothing, nil
	}

	return service.Answer(ctx, report)
}

// reports returns the route and a stop that waits even for a database call
// that outlasts HTTP shutdown. No handler can start another save after stop.
func reports(log *slog.Logger, opts Options, timeout time.Duration) (http.HandlerFunc, func()) {
	checker, setup := wirecheck.New(serverv1.Schemas)
	saves := &saveGuard{RWMutex: sync.RWMutex{}, accepting: setup == nil}
	refused := newRefusals()

	return func(writer http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), timeout)
		defer cancel()

		control := http.NewResponseController(writer)
		deadline, _ := ctx.Deadline()
		_ = control.SetWriteDeadline(time.Now().Add(reportWriteLimit))
		_ = control.SetReadDeadline(deadline)

		if opts.Reports == nil {
			refused.unavailable(ctx, log, writer,
				"worker reports need a direct connection to PostgreSQL")

			return
		}

		saves.RLock()

		if !saves.accepting || !opts.AdmitReport() {
			saves.RUnlock()

			refused.unavailable(ctx, log, writer, "try again shortly")

			return
		}

		raw, readErr := io.ReadAll(io.LimitReader(req.Body, reportLimit+1))
		report, valid := decodeReport(checker.Within(reportLimit), raw)

		if readErr != nil || !valid {
			saves.RUnlock()

			refused.refuse(ctx, log, writer, report.ID, http.StatusBadRequest, "invalid-request",
				"invalid worker report")

			return
		}

		wait, err := opts.Reports.Report(ctx, report)

		saves.RUnlock()

		var answer worker.Answer

		if err == nil {
			answer, err = saves.answer(req.Context(), opts.Reports, report, wait)
		}

		refused.answerReport(ctx, log, writer, report.ID, answer, err)
	}, saves.close
}

func (r *refusals) answerReport(ctx context.Context, log *slog.Logger, writer http.ResponseWriter,
	identifier string, answer worker.Answer, err error,
) {
	// A removed worker learns it from the answer, which is no refusal.
	msg := encodeAnswer(answer)
	if errors.Is(err, worker.ErrRemoved) {
		msg.Removed, err = new(true), nil
	}

	switch {
	case errors.Is(err, worker.ErrNameInUse):
		r.refuse(ctx, log, writer, identifier, http.StatusConflict, "name-in-use",
			"another worker has that name, maybe one that's gone for good: "+
				"afakt worker remove NAME frees it")
	case err != nil:
		r.refuse(ctx, log.With("error", err), writer, identifier, http.StatusServiceUnavailable,
			"database-unavailable", "couldn't save the report")
	default:
		r.accepted(identifier)
		writer.Header().Set("Content-Type", "application/json")

		if json.MarshalWrite(writer, msg) != nil {
			log.DebugContext(ctx, "worker disconnected")
		}
	}
}

// refuse answers a refused report, and logs it only if that's news.
func (r *refusals) refuse(ctx context.Context, log *slog.Logger, writer http.ResponseWriter,
	identifier string, status int, code, detail string,
) {
	if !r.news(identifier, code) {
		log = slog.New(slog.DiscardHandler)
	}

	refuse(ctx, log, writer, identifier, status, code, detail)
}

// unavailable refuses a report before anybody has read whose it is.
func (r *refusals) unavailable(
	ctx context.Context, log *slog.Logger, writer http.ResponseWriter, detail string,
) {
	r.refuse(ctx, log, writer, "", http.StatusServiceUnavailable, "workers-unavailable", detail)
}

func refuse(ctx context.Context, log *slog.Logger, writer http.ResponseWriter,
	identifier string, status int, code, detail string,
) {
	var trace [16]byte

	rand.Read(trace[:])

	problem := serverv1.Error{
		Title: http.StatusText(status), Status: status, Code: code, Detail: detail,
		TraceID: hex.EncodeToString(trace[:]), Errors: nil,
	}

	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(status)

	err := json.MarshalWrite(writer, problem)

	log.WarnContext(ctx, "refused a worker's request", "code", code, "worker_id", identifier,
		"trace_id", problem.TraceID, "disconnected", err != nil)
}

func decodeReport(checker *wirecheck.Checker, raw []byte) (worker.Report, bool) {
	var report worker.Report

	msg, err := wirecheck.Decode[serverv1.WorkerReport](checker, "WorkerReport", raw)
	if err != nil {
		return report, false
	}

	all, free, ready := msg.Capacity, msg.Allocatable, msg.Conditions[0]
	report.ID, err = typeid.Parse("worker", msg.Id)
	report.Name, report.Version = msg.Name, msg.Version
	report.Run, report.Sequence = msg.Run, msg.Sequence
	report.OS, report.Architecture = msg.Labels.Os, msg.Labels.Architecture
	report.Hypervisor, report.NotReadyReason = msg.Labels.Hypervisor, ready.Reason
	report.Capacity.CPUs, report.Capacity.Workloads = all.Cpus, all.Workloads
	report.Allocatable.CPUs, report.Allocatable.Workloads = free.Cpus, free.Workloads

	var total, available, overhead error

	report.Capacity.MemoryBytes, total = worker.ParseBytes(all.Memory)
	report.Allocatable.MemoryBytes, available = worker.ParseBytes(free.Memory)
	report.OverheadMemoryBytes, overhead = worker.ParseBytes(msg.WorkloadOverhead.Memory)

	var startsErr error

	report.Complete = msg.Complete != nil && *msg.Complete
	report.Starts, startsErr = decodeStarts(msg.Starts)

	if msg.Control != nil {
		report.Control = new(int64(*msg.Control))
	}

	return report, errors.Join(err, total, available, overhead, startsErr) == nil &&
		workload.ValidWorkerName(msg.Name) &&
		(ready.Status == serverv1.WorkerReportConditionStatusTrue) == (ready.Reason == "")
}

// decodeStarts reads the entries of a report. The server doesn't keep the phase.
func decodeStarts(entries *[]serverv1.WorkerReportStart) ([]worker.StartReport, error) {
	if entries == nil {
		return nil, nil
	}

	starts := make([]worker.StartReport, 0, len(*entries))

	var failed error

	for _, entry := range *entries {
		identifier, idErr := typeid.Parse("workload_start", entry.Id)
		started, timeErr := decodeTime(entry.StartedAt)
		failed = errors.Join(failed, idErr, timeErr)

		var progress *int64
		if entry.Progress != nil {
			progress = new(int64(*entry.Progress))
		}

		starts = append(starts, worker.StartReport{
			ID: identifier, Reservation: uint64(max(entry.Reservation, 0)),
			Phase: worker.Phase(entry.Phase), StartedAt: started, Progress: progress,
		})
	}

	return starts, failed
}

// decodeTime reads a time in RFC 3339 that a message may leave out.
func decodeTime(text *string) (time.Time, error) {
	if text == nil {
		return time.Time{}, nil
	}

	instant, err := time.Parse(time.RFC3339Nano, *text)

	return instant, errors.Join(err)
}

// encodeAnswer leaves out what the answer doesn't have, so that an answer with
// nothing to say is empty.
func encodeAnswer(answer worker.Answer) serverv1.WorkerReportAnswer {
	var msg serverv1.WorkerReportAnswer

	if answer.Control > 0 {
		msg.Control = new(int(answer.Control))
	}

	if len(answer.Reserved) > 0 {
		offers := make([]serverv1.WorkerReservation, 0, len(answer.Reserved))
		for _, offer := range answer.Reserved {
			offers = append(offers, serverv1.WorkerReservation{
				Start: offer.StartID, Reservation: int(min(offer.Reservation, maxNumber)),
			})
		}

		msg.Reservations = &offers
	}

	if len(answer.Stops) == 0 {
		return msg
	}

	stops := make([]serverv1.WorkerStop, 0, len(answer.Stops))
	for _, stop := range answer.Stops {
		stops = append(stops, serverv1.WorkerStop{
			Start: stop.StartID, Reservation: int(min(stop.Reservation, maxNumber)),
			Reason:           stop.Reason,
			TerminationGrace: strconv.FormatInt(int64(stop.Grace/time.Second), 10) + "s",
			Unknown:          stop.Unknown,
		})
	}

	msg.Stops = &stops

	return msg
}
