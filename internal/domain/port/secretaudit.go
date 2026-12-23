// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// SecretAuditLog keeps the audit entries of secrets. An entry stays after its
// secret is deleted, and can come before the record of a new secret.
type SecretAuditLog interface {
	// AppendSecretAudit returns once the entry is durable.
	AppendSecretAudit(ctx context.Context, entry secret.AuditEntry) error
	// HasSecretCreation reports whether the log has a secret.Created entry for the ID.
	HasSecretCreation(ctx context.Context, secretID string) (bool, error)
}
