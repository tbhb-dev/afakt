// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstest

import (
	"context"
	"log/slog"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
)

// Recover runs what a server does at its start over values. This server has no
// records, and its audit log explains every value, so it deletes each value that it
// takes for its own: those of the deployment of [Key].
func Recover(ctx context.Context, values app.ValueStore) error {
	return app.New(
		noRecords{nil}, values, everyCreation{nil}, held{}, slog.New(slog.DiscardHandler),
		deployment,
	).Recover(ctx)
}

type noRecords struct{ app.Records }

func (noRecords) ReadSecret(context.Context, string) (secrets.Secret, error) {
	var none secrets.Secret

	return none, secrets.ErrNotFound
}

type everyCreation struct{ app.AuditLog }

func (everyCreation) Has(context.Context, audit.Action, string) (bool, error) { return true, nil }

type held struct{}

func (held) Held(context.Context) error { return nil }
