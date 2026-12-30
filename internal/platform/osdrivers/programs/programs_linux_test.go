// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	host "go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs/programstest"
)

func TestDriver(t *testing.T) {
	t.Parallel()

	const homeEnv, dataEnv, user = "HOME", "XDG_DATA_HOME", "/home/user"

	home := programs.Folders{
		Root: "/home/user/.local/share/afaktup", Commands: "/home/user/.local/bin",
	}
	data := programs.Folders{Root: "/data/afaktup", Commands: home.Commands}

	var (
		driver host.Driver
		none   programs.Folders
	)

	check := func(env map[string]string, want programs.Folders, err error) {
		t.Helper()
		programstest.Folders(t, driver, env, want, err)
	}
	check(map[string]string{homeEnv: user}, home, nil)
	check(map[string]string{homeEnv: user, dataEnv: "/data"}, data, nil)
	check(map[string]string{homeEnv: user, dataEnv: "data"}, home, nil)
	check(map[string]string{homeEnv: "user", dataEnv: "/data"}, none, programs.ErrNoHome)
	check(nil, none, programs.ErrNoHome)
	programstest.Run(t, driver, "linux")
}
