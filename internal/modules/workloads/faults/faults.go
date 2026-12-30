// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of workloads. Each name is the name of the fault's page.
package faults

import (
	"context"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/platform/faults"
)

// CachedImageDamaged is a cached part of an image that doesn't match its digest.
func CachedImageDamaged() faults.Fault { return faults.Declare("cached-image-damaged") }

// ImageDownloadSlow is a download of an image that stopped.
func ImageDownloadSlow() faults.Fault { return faults.Declare("image-download-slow") }

// ImageRegistryUnreachable is a registry of images that doesn't answer.
func ImageRegistryUnreachable() faults.Fault { return faults.Declare("image-registry-unreachable") }

// WorkerIdentityUnavailable is a worker's durable identity that it can't read or save.
func WorkerIdentityUnavailable() faults.Fault { return faults.Declare("worker-identity-unavailable") }

// ReportWorkerIdentity reports failure or recovery of the worker's identity.
func ReportWorkerIdentity(
	ctx context.Context,
	log *slog.Logger,
	resolved bool,
	since time.Time,
	tries int,
	lastError string,
) {
	state := faults.Unresolved
	if resolved {
		state = faults.Ended
	}

	faults.LogReporter{Log: log}.Report(ctx, faults.Report{
		Fault: WorkerIdentityUnavailable(), Subject: "worker.json", State: state,
		Since: since, Tries: tries, LastError: lastError, Source: "open worker identity",
	})
}

// All returns every fault of workloads.
func All() []faults.Fault {
	return []faults.Fault{
		CachedImageDamaged(),
		ImageDownloadSlow(),
		ImageRegistryUnreachable(),
		WorkerIdentityUnavailable(),
	}
}
