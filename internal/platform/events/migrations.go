// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package events

import (
	"embed"
	"io/fs"
)

//go:embed migrate
var migrations embed.FS

// Migrations are the files that create the outbox and the history of records, in
// the folders sqlite and postgresql, as [database.Collect] takes them.
func Migrations() fs.FS {
	files, _ := fs.Sub(migrations, "migrate") // Sub refuses only a malformed name.

	return files
}
