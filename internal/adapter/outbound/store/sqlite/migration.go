// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import "embed"

//go:embed migrations/*.up.sql
var migrations embed.FS
