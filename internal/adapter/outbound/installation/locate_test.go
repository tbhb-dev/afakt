// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package installation //nolint:testpackage // The system is a parameter here.

import "testing"

func TestLocate(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		"HOME":          "/home/u",
		"XDG_DATA_HOME": "relative",
		"LOCALAPPDATA":  "/local",
	}

	getenv := func(name string) string { return env[name] }

	for system, want := range map[string]Installation{
		"linux":   New("/home/u/.local/share/afakt", "/home/u/.local/bin"),
		"darwin":  New("/home/u/Library/Application Support/dev.afakt", "/home/u/.local/bin"),
		windowsOS: New("/local/Programs/afakt", ""),
	} {
		got, err := locate(system, getenv)
		if err != nil || got != want {
			t.Errorf("%s: %+v, %v; want %+v", system, got, err, want)
		}

		_, err = locate(system, func(string) string { return "" })
		if err == nil {
			t.Errorf("%s: installed without a folder", system)
		}
	}

	env["XDG_DATA_HOME"] = "/data"

	got, err := locate("linux", getenv)
	if err != nil || got != New("/data/afakt", "/home/u/.local/bin") {
		t.Errorf("XDG_DATA_HOME: %+v, %v", got, err)
	}
}
