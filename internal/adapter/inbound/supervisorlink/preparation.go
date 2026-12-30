// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// decodeClaimQuery reads the start from the path, and the worker, its run and the
// reservation from a query that has each of them once, and nothing else.
func decodeClaimQuery(start, raw string) (worker.Claim, bool) {
	query, err := url.ParseQuery(raw)
	run, hasRun := number(query.Get("run"), 1)
	reservation, hasReservation := number(query.Get("reservation"), 1)
	startID, startErr := typeid.Parse("workload_start", start)
	workerID, workerErr := typeid.Parse("worker", query.Get("id"))

	once := len(query) == 3 && len(query["id"]) == 1 && len(query["run"]) == 1 &&
		len(query["reservation"]) == 1

	return worker.Claim{
		StartID: startID, WorkerID: workerID,
		Run: uint64(max(run, 0)), Reservation: uint64(max(reservation, 0)),
	}, once && hasRun && hasReservation && errors.Join(err, startErr, workerErr) == nil
}

// preparation answers a worker with what it needs to prepare a start that it
// holds. The answer has the listed fields only.
func preparation(log *slog.Logger, starts workers.Starts, timeout time.Duration) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		ctx, cancel := context.WithTimeout(request.Context(), timeout)
		defer cancel()

		if starts == nil {
			refuse(ctx, log, writer, "", http.StatusServiceUnavailable, "workers-unavailable",
				"this needs a direct connection to PostgreSQL")

			return
		}

		claim, valid := decodeClaimQuery(request.PathValue("id"), request.URL.RawQuery)
		if !valid {
			refuse(ctx, log, writer, "", http.StatusBadRequest, "invalid-request",
				"invalid request about a start")

			return
		}

		needs, err := starts.Preparation(ctx, claim)
		if errors.Is(err, worker.ErrImageNotResolved) {
			refuse(ctx, log.With("start", claim.StartID), writer, claim.WorkerID,
				http.StatusConflict, "image-not-resolved",
				"the server has no digest for the image of this start")

			return
		}

		if err != nil {
			route := claimRoute{log: log, timeout: timeout, refused: "preparation-not-accepted"}
			route.refuseClaim(ctx, writer, claim, err)

			return
		}

		writer.Header().Set("Content-Type", "application/json")

		if json.MarshalWrite(writer, encodePreparation(needs)) != nil {
			log.DebugContext(ctx, "worker disconnected")
		}
	}
}

// encodePreparation adds the disks of every job, which no spec can change yet.
func encodePreparation(needs worker.Preparation) serverv1.StartPreparation {
	sizes := workload.DefaultDiskSizes()

	return serverv1.StartPreparation{
		WorkloadID: needs.WorkloadID, Image: needs.Image, ImageDigest: needs.ImageDigest,
		Resources: serverv1.StartGuestSize{Vcpus: needs.VCPUs, Memory: needs.Memory},
		Disks: []serverv1.StartDisk{
			{Name: serverv1.StartDiskNameWorkspace, Size: worker.FormatBytes(sizes.Workspace)},
			{Name: serverv1.StartDiskNameScratch, Size: worker.FormatBytes(sizes.Scratch)},
		},
	}
}
