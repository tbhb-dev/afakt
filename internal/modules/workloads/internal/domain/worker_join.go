// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// JudgeJoin says what a join with this lasting key gets from a token at now. It's
// a repeat if the token was used with the same key, so that the join gets the
// same worker again, because an answer may have been lost.
func JudgeJoin(token workloads.WorkerToken, key []byte, now time.Time) (bool, error) {
	use := identity.JudgeTokenUse(identity.OneTimeToken{
		ExpiresAt: token.ExpiresAt,
		UsedAt:    token.UsedAt,
		UsedBy:    token.LastingKey,
	}, key, now)

	if use == identity.TokenUsedByOther {
		return false, &workloads.WorkerTokenUsedError{TokenID: token.ID}
	}

	if use == identity.TokenEnded {
		return false, fmt.Errorf("%w: it has ended", workloads.ErrWorkerTokenRefused)
	}

	return use == identity.TokenRepeat, nil
}
