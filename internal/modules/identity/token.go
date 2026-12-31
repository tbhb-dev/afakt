// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// Audience is the service that accepts a workload's token.
type Audience string

// The audiences of a workload's tokens.
const (
	AudienceWorkloadAPI Audience = "workload-api"
	AudienceAPI         Audience = "api"
	AudienceModels      Audience = "llm"
)

// WorkloadToken names the token that a caller wants for one instance of a workload.
type WorkloadToken struct {
	WorkloadID string
	Instance   uint64 // From 1 up.
	Audience   Audience
	// VouchedAt is when a worker last vouched for the supervisor. Only a token for the
	// workload API has it, and each one does.
	VouchedAt time.Time
}

// Token is a signed token. ID is its jti, which an audit record can have, and Value prints
// as [secret].
type Token struct {
	Value     secrets.Bytes
	ID        string
	ExpiresAt time.Time
}
