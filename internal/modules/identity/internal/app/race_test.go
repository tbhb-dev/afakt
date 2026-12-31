// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
)

// raceRecords lets another server run right before the row of this one.
type raceRecords struct {
	app.Records

	other func()
}

func (r *raceRecords) InsertAuthority(
	ctx context.Context, authority identity.Authority, now time.Time,
) error {
	if other := r.other; other != nil {
		r.other = nil

		other()
	}

	return r.Records.InsertAuthority(ctx, authority, now)
}
