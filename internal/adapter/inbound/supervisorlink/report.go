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
	"sync"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	reportLimit      = 64 << 10
	reportWriteLimit = 15 * time.Second
)

// reports returns the route and a stop that waits even for a database call
// that outlasts HTTP shutdown. No handler can start another save after stop.
func reports(log *slog.Logger, opts Options, timeout time.Duration) (http.HandlerFunc, func()) {
	var saves sync.RWMutex

	checker, setup := wirecheck.New(serverv1.Schemas)
	accepting := setup == nil

	stop := func() {
		saves.Lock()
		accepting = false
		saves.Unlock()
	}

	return func(writer http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), timeout)
		defer cancel()

		control := http.NewResponseController(writer)
		deadline, _ := ctx.Deadline()
		_ = control.SetWriteDeadline(time.Now().Add(reportWriteLimit))
		_ = control.SetReadDeadline(deadline)

		if opts.Reports == nil {
			refuse(ctx, log, writer, "", http.StatusServiceUnavailable, "workers-unavailable",
				"worker reports need a direct connection to PostgreSQL")

			return
		}

		saves.RLock()

		if !accepting || !opts.AdmitReport() {
			saves.RUnlock()

			refuse(ctx, log, writer, "", http.StatusServiceUnavailable,
				"workers-unavailable", "try again shortly")

			return
		}

		raw, readErr := io.ReadAll(io.LimitReader(req.Body, reportLimit+1))
		report, valid := decodeReport(checker.Within(reportLimit), raw)

		if readErr != nil || !valid {
			saves.RUnlock()

			refuse(ctx, log, writer, report.ID, http.StatusBadRequest, "invalid-request",
				"invalid worker report")

			return
		}

		wait, err := opts.Reports.Report(ctx, report)

		saves.RUnlock()

		if err == nil {
			wait()
		}

		answerReport(ctx, log, writer, report.ID, err)
	}, stop
}

func answerReport(ctx context.Context, log *slog.Logger, writer http.ResponseWriter,
	identifier string, err error,
) {
	switch {
	case errors.Is(err, worker.ErrNameInUse):
		refuse(ctx, log, writer, identifier, http.StatusConflict, "name-in-use",
			"another worker has that name")
	case err != nil:
		refuse(ctx, log.With("error", err), writer, identifier, http.StatusServiceUnavailable,
			"database-unavailable", "couldn't save the report")
	default:
		writer.Header().Set("Content-Type", "application/json")

		if json.MarshalWrite(writer, serverv1.WorkerReportAnswer{}) != nil {
			log.DebugContext(ctx, "worker disconnected")
		}
	}
}

func refuse(ctx context.Context, log *slog.Logger, writer http.ResponseWriter,
	identifier string, status int, code, detail string,
) {
	var trace [16]byte

	rand.Read(trace[:])

	problem := serverv1.Error{
		Title: http.StatusText(status), Status: status, Code: code, Detail: detail,
		TraceId: hex.EncodeToString(trace[:]), Errors: nil,
	}

	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(status)

	err := json.MarshalWrite(writer, problem)

	log.WarnContext(ctx, "refused a worker's request", "code", code, "worker_id", identifier,
		"trace_id", problem.TraceId, "disconnected", err != nil)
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

// decodeStarts reads the entries of a report. The server keeps neither the phase
// nor the progress of a preparation yet.
func decodeStarts(entries *[]serverv1.WorkerReportStart) ([]worker.StartReport, error) {
	if entries == nil {
		return nil, nil
	}

	starts := make([]worker.StartReport, 0, len(*entries))

	var failed error

	for _, entry := range *entries {
		id, idErr := typeid.Parse("workload_start", entry.Id)
		started, timeErr := decodeTime(entry.StartedAt)
		failed = errors.Join(failed, idErr, timeErr)

		starts = append(starts, worker.StartReport{
			ID: id, Reservation: uint64(max(entry.Reservation, 0)),
			Phase: worker.Phase(entry.Phase), StartedAt: started,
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
