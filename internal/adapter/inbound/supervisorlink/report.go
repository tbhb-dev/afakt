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
	refused := newRefusals()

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
			refused.unavailable(ctx, log, writer,
				"worker reports need a direct connection to PostgreSQL")

			return
		}

		saves.RLock()

		if !accepting || !opts.AdmitReport() {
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

		if err == nil && wait() {
			err = worker.ErrRemoved // Somebody removed the worker while the report was open.
		}

		refused.answerReport(ctx, log, writer, report.ID, err)
	}, stop
}

func (r *refusals) answerReport(ctx context.Context, log *slog.Logger, writer http.ResponseWriter,
	identifier string, err error,
) {
	// A removed worker learns it from the answer, which is no refusal.
	var answer serverv1.WorkerReportAnswer
	if errors.Is(err, worker.ErrRemoved) {
		answer.Removed, err = new(true), nil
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

		if json.MarshalWrite(writer, answer) != nil {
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

	return report, errors.Join(err, total, available, overhead) == nil &&
		workload.ValidWorkerName(msg.Name) &&
		(ready.Status == serverv1.WorkerReportConditionStatusTrue) == (ready.Reason == "")
}
