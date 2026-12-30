// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package secretstest has a fake value store, and the module's own secrets service on
// fakes, for the tests that need one.
package secretstest

import (
	"context"
	"log/slog"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

const deployment = "d1"

// Backend stands for what a grant reads and writes besides values: the records, the audit
// log, and the server's lock.
type Backend interface {
	ReadSecret(ctx context.Context, id string) (secrets.Secret, error)
	SetSecretState(
		ctx context.Context, read secrets.Secret, next secrets.State, reason string,
	) error
	AppendSecretAudit(ctx context.Context, entry audit.Record) error
	Held(ctx context.Context) error
}

// The service reaches nothing else of its records and its audit log in a grant.
type records struct {
	app.Records
	Backend
}

func (r records) ReadSecret(ctx context.Context, id string) (secrets.Secret, error) {
	return r.Backend.ReadSecret(ctx, id)
}

func (r records) SetSecretState(
	ctx context.Context, read secrets.Secret, next secrets.State, reason string,
) error {
	return r.Backend.SetSecretState(ctx, read, next, reason)
}

type auditLog struct {
	app.AuditLog
	Backend
}

func (a auditLog) AppendSecretAudit(ctx context.Context, entry audit.Record) error {
	return a.Backend.AppendSecretAudit(ctx, entry)
}

// NewService returns a secrets service on backend and values, which [Put] fills.
func NewService(backend Backend, values app.ValueStore, log *slog.Logger) *app.Service {
	return app.New(
		records{nil, backend}, values, auditLog{nil, backend}, backend, log, deployment,
	)
}

// Key is where a service of [NewService] keeps the value of one version of a secret.
func Key(secretID string, version uint64) string {
	return domain.Key(deployment, secretID, version)
}
