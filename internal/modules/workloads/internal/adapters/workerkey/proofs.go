// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerkey

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// Statement signs the statement that proves this worker to its server, with the
// lasting key. It fails as [Keeper.Key] does, or with [spiffe.ErrStatement].
func (k *Keeper) Statement(
	ctx context.Context, subject spiffe.ID, request spiffe.Secret, now time.Time,
) (spiffe.Secret, error) {
	key, err := k.Key(ctx)
	if err != nil {
		return spiffe.Secret{}, err
	}

	return spiffe.SignStatement(key, subject, request, now)
}
