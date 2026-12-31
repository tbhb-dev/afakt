// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The audit records of the worker API's routes.

package main

import (
	"context"
	"crypto/x509"
	"log/slog"
	"sync"
	"time"

	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	"go.tbhb.dev/afakt/internal/modules/audit"
	identityactions "go.tbhb.dev/afakt/internal/modules/identity/actions"
	workloadsactions "go.tbhb.dev/afakt/internal/modules/workloads/actions"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	// Repeated refusals of one rule from one address count together for this long,
	// and all of them get at most this many records in it. A stranger can't fill
	// the disk that way.
	refusalWindow  = time.Minute
	refusalRecords = 100
)

// workerAudit writes the audit records of the routes to join.
type workerAudit struct {
	identities, workers audit.Logger
	log                 *slog.Logger
	limit               *refusalLimit
}

// Issued records a certificate that a lasting key got.
func (a *workerAudit) Issued(
	ctx context.Context, workerID string, certificate *x509.Certificate, address string,
) error {
	var record audit.Record

	record.Action, record.WorkerID = identityactions.CertificateIssued(), workerID
	record.Serial, record.Address = certificate.SerialNumber.Text(16), address

	return a.identities.Log(ctx, record)
}

// Refused records a refused proof, unless one like it has a record already.
func (a *workerAudit) Refused(
	ctx context.Context, route, address string, refusal workerapi.RefusalError,
) {
	record, logger := audit.Record{}, a.workers

	switch {
	case refusal.Rule == workerapi.RuleNotIssued:
		record.Action, logger = identityactions.CertificateChecked(), a.identities
		// A forged certificate can name anything.
		if _, err := typeid.Parse("worker", refusal.WorkerID); err == nil {
			record.WorkerID = refusal.WorkerID
		}

		if len(refusal.Serial) <= 40 {
			record.Serial = refusal.Serial
		}
	case route == "POST /v1/token":
		record.Action, logger = identityactions.CertificateIssued(), a.identities
	default:
		record.Action = workloadsactions.Joined()
	}

	record.Rule, record.Address = refusal.Rule, address

	record.Count = a.limit.take(record.Action.Name + " " + record.Rule + " " + address)
	if record.Count == 0 {
		return
	}

	// The record also gets written when the caller has gone.
	err := logger.Log(context.WithoutCancel(ctx), record)
	if err != nil {
		a.log.ErrorContext(ctx, "couldn't write the audit record of a refusal", "error", err)
	}
}

// refusalLimit counts repeated refusals together.
type refusalLimit struct {
	now func() time.Time

	// The mutex guards the rest.
	mutex   sync.Mutex
	seen    map[string]*refusalSeen
	since   time.Time // The start of the present window.
	written int       // Records in it.
}

type refusalSeen struct {
	written time.Time // Of its last record.
	counted uint64    // Refusals since then.
}

func newRefusalLimit(now func() time.Time) *refusalLimit {
	return &refusalLimit{now: now, seen: map[string]*refusalSeen{}}
}

// take counts one refusal of a kind. It returns how many refusals the record of this
// one stands for, or 0 if it gets none.
func (l *refusalLimit) take(kind string) uint64 {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	now := l.now()
	if now.Sub(l.since) >= refusalWindow {
		l.since, l.written = now, 0

		for old, seen := range l.seen {
			if now.Sub(seen.written) >= refusalWindow && seen.counted == 0 {
				delete(l.seen, old)
			}
		}
	}

	seen := l.seen[kind]
	if seen == nil {
		if l.written >= refusalRecords {
			return 0
		}

		seen = &refusalSeen{}
		l.seen[kind] = seen
	}

	seen.counted++

	if l.written >= refusalRecords || now.Sub(seen.written) < refusalWindow {
		return 0
	}

	counted := seen.counted
	seen.written, seen.counted = now, 0
	l.written++

	return counted
}
