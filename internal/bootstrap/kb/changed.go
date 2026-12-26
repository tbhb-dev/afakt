// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
)

// Changed selects changed knowledge base paths for the post-edit hook.
func Changed(ctx context.Context, dir, file string, since time.Time) (
	string, func(page string) bool,
) {
	return gitsnapshot.Changed(ctx, dir, file, "docs/src", since)
}
