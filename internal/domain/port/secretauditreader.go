// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// SecretAuditReader reads the audit log that SecretAuditLog writes.
type SecretAuditReader interface {
	// ReadSecretAudit returns the entries in the order in which they were written.
	ReadSecretAudit(ctx context.Context, query secret.AuditQuery) ([]secret.AuditRecord, error)
}
