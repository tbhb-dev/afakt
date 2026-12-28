// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import (
	"embed"
	"time"
)

// Migrations returns the files that a start applies.
func Migrations() embed.FS { return migrations }

// WithWait returns d with another limit for the wait for a held lock.
func (d Direct) WithWait(wait time.Duration) Direct {
	d.wait = wait

	return d
}
