// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
)

// LLMProfileStore persists LLM profile records. A write with an old revision
// fails with llmprofile.ErrStale.
type LLMProfileStore interface {
	// InsertLLMProfile fails with llmprofile.ErrExists while the project has the same Ref.
	InsertLLMProfile(ctx context.Context, profile llmprofile.Profile) error
	ReadLLMProfile(
		ctx context.Context,
		projectID string,
		key llmprofile.Lookup,
	) (llmprofile.Record, error)
	// ListLLMProfiles returns the newest first. An empty secretID means all.
	ListLLMProfiles(ctx context.Context, projectID, secretID string) ([]llmprofile.Record, error)
	UpdateLLMProfileSecret(ctx context.Context, id string, revision uint64, secretID string) error
	DeleteLLMProfile(ctx context.Context, id string, revision uint64) error
}
