// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package relay

import "context"

// Pass makes one pass, as the activity does.
func (r Relay) Pass(ctx context.Context) error { return r.pass(ctx, func() {}) }

// WithPage returns the relay with pages of this many rows.
func (r Relay) WithPage(rows int) Relay {
	r.page = rows

	return r
}
