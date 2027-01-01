// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The audit records of the worker API's routes.

package main

import (
	"context"
	"crypto/x509"

	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	"go.tbhb.dev/afakt/internal/modules/audit"
	identityactions "go.tbhb.dev/afakt/internal/modules/identity/actions"
	workloadsactions "go.tbhb.dev/afakt/internal/modules/workloads/actions"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// A certificate's serial number in an audit record, in hexadecimal.
const hexBase, maxSerial = 16, 40

// workerAudit writes the audit records of the routes to join.
type workerAudit struct {
	identities, workers audit.Logger
	limit               *audit.RefusalLimit
}

// Issued records a certificate that a lasting key got.
func (a *workerAudit) Issued(
	ctx context.Context, workerID string, certificate *x509.Certificate, address string,
) error {
	var record audit.Record

	record.Action, record.WorkerID = identityactions.CertificateIssued(), workerID
	record.Serial, record.Address = certificate.SerialNumber.Text(hexBase), address

	return a.identities.Log(ctx, record)
}

// Reissued records a token that a worker got for a supervisor. It has no token.
func (a *workerAudit) Reissued(ctx context.Context, token workerapi.Reissued) error {
	var record audit.Record

	record.Action, record.WorkerID = identityactions.TokenReissued(), token.WorkerID
	record.WorkloadInstanceID, record.TokenJTI = token.InstanceID, token.TokenJTI
	record.Address = token.Address

	return a.identities.Log(ctx, record)
}

// Refused records a refused proof, unless one like it has a record already.
func (a *workerAudit) Refused(
	ctx context.Context, route, address string, refusal workerapi.RefusalError,
) error {
	var record audit.Record

	logger := a.workers

	switch {
	case refusal.Rule == workerapi.RuleNotIssued:
		record.Action, logger = identityactions.CertificateChecked(), a.identities
		// A forged certificate can name anything.
		_, err := typeid.Parse("worker", refusal.WorkerID)
		if err == nil {
			record.WorkerID = refusal.WorkerID
		}

		if len(refusal.Serial) <= maxSerial {
			record.Serial = refusal.Serial
		}
	case route == "POST /v1/token":
		record.Action, logger = identityactions.CertificateIssued(), a.identities
	default:
		record.Action = workloadsactions.Joined()
	}

	record.Rule, record.Address = refusal.Rule, address

	record.Count = a.limit.Take(record.Action.Name + " " + record.Rule + " " + address)
	if record.Count == 0 {
		return nil
	}

	// The record also gets written when the caller has gone.
	return logger.Log(context.WithoutCancel(ctx), record)
}
