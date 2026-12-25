// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import "embed"

// Migrations returns the files that a start applies.
func Migrations() embed.FS { return migrations }
