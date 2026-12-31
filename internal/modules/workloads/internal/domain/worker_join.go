// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"bytes"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// JudgeJoin says what a join with this lasting key gets from a token at now. It's
// a repeat if the token was used with the same key, so that the join gets the
// same worker again, because an answer may have been lost.
func JudgeJoin(token workloads.WorkerToken, key []byte, now time.Time) (bool, error) {
	used := !token.UsedAt.IsZero()

	switch {
	// Also after the end, so that the worker learns that another one was first.
	case used && !bytes.Equal(token.LastingKey, key):
		return false, &workloads.WorkerTokenUsedError{TokenID: token.ID}
	case !now.Before(token.ExpiresAt):
		return false, fmt.Errorf("%w: it has ended", workloads.ErrWorkerTokenRefused)
	default:
		return used, nil
	}
}
