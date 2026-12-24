// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs_test

import (
	"testing"

	host "go.tbhb.dev/afakt/internal/driver/macos/programs"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/programstest"
)

func TestDriver(t *testing.T) {
	t.Parallel()

	home := programs.Folders{
		Root:     "/Users/user/Library/Application Support/dev.afaktup",
		Commands: "/Users/user/.local/bin",
	}

	var (
		driver host.Driver
		none   programs.Folders
	)

	programstest.Folders(t, driver, map[string]string{"HOME": "/Users/user"}, home, nil)
	programstest.Folders(t, driver, map[string]string{"HOME": "user"}, none, programs.ErrNoHome)
	programstest.Folders(t, driver, nil, none, programs.ErrNoHome)
	programstest.Run(t, driver, "darwin")
}
