// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/release"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
)

// The programs that each release has beside mainProgram, and a script that works.
const (
	server   = "afakt-server"
	worker   = "afakt-worker"
	workload = "afakt-workload"
	answer   = "echo v1"
)

// A script stands for a program, so that no test starts a copy of itself.
type script struct {
	body string
	mode os.FileMode
}

func (s script) write(t *testing.T, path string) {
	t.Helper()

	// A program that another test starts meanwhile would keep this file open for
	// writing, and then Linux can refuse to run it: "text file busy".
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	write(t, path, "#!/bin/sh\n"+s.body+"\n")
	check(t, os.Chmod(path, s.mode))
}

// try makes a version from scripts, and returns the error of its trial.
func try(t *testing.T, scripts map[string]script) string {
	t.Helper()

	inst := install(t)
	folder := inst.Folder("v1")
	check(t, os.MkdirAll(filepath.Join(folder, "a folder"), folderMode))

	for name, script := range scripts {
		if script.mode != 0 {
			script.write(t, filepath.Join(folder, name))
		}
	}

	err := inst.Try(t.Context(), release.Current, "v1")
	if err != nil {
		return strings.ReplaceAll(err.Error(), folder, "FOLDER")
	}

	return ""
}

func TestTryPrograms(t *testing.T) {
	t.Parallel()

	const afakt, thirdParty = "afakt", "cloud-hypervisor"

	if (host.Driver{}).Executable(afakt) != afakt {
		t.Skip("a shell script is no program here")
	}

	works, older, missing := script{answer, programMode},
		script{"echo v2", programMode}, script{"", 0}

	for name, test := range map[string]struct {
		change map[string]script
		want   string
	}{
		"complete": {nil, ""},
		"third-party version": {
			map[string]script{thirdParty: {`[ "$*" = --version ] && echo "cloud-hypervisor v48.0"`, programMode}}, "",
		},
		"broken third-party program": {
			map[string]script{thirdParty: {"echo no memory >&2; exit 3", programMode}},
			`cloud-hypervisor of v1: try FOLDER/cloud-hypervisor: exit status 3: "no memory"`,
		},
		"afakt with a wrong version": {
			map[string]script{afakt: older}, `afakt of v1: it gives another version: "v2\n"`,
		},
		"afakt-workload with a line after its version": {
			map[string]script{workload: {"echo v1; echo more", programMode}},
			`afakt-workload of v1: it gives another version: "v1\nmore\n"`,
		},
		"broken afakt": {
			map[string]script{afakt: {"echo v1; echo no memory >&2; exit 3", programMode}},
			`afakt of v1: try FOLDER/afakt: exit status 3: "no memory"`,
		},
		"no afakt": {map[string]script{afakt: missing}, "afakt of v1: it's missing or can't run"},
		"no afakt-server": {
			map[string]script{server: missing}, "afakt-server of v1: it's missing or can't run",
		},
		"no afakt-workload": {
			map[string]script{workload: missing}, "afakt-workload of v1: it's missing or can't run",
		},
		"a new program of afakt's with a wrong version": {
			map[string]script{"afakt-example": older}, `afakt-example of v1: it gives another version: "v2\n"`,
		},
		"afakt-workload without its execute bit": {
			map[string]script{workload: {works.body, fileMode}},
			"afakt-workload of v1: it's missing or can't run",
		},
	} {
		// Starting afaktup or the README, or the folder beside them, fails each case.
		scripts := map[string]script{
			afakt: works, server: works, worker: works, workload: works,
			updater: {"exit 1", programMode}, "README": {"exit 1", fileMode},
		}
		maps.Copy(scripts, test.change)

		if got := try(t, scripts); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

// Every release with one fault in one program, against what has to hold for it.
func TestTryProgramsWithOneFault(t *testing.T) {
	t.Parallel()

	if (host.Driver{}).Executable(updater) != updater {
		t.Skip("a shell script is no program here")
	}

	const vendor = "cloud-hypervisor"

	own := []string{mainProgram, server, worker, workload}
	works := script{answer, programMode}
	release := map[string]script{vendor: works, "afakt-example": works}

	for _, name := range own {
		release[name] = works
	}

	for name := range release {
		prefix := name + " of v1: "
		missing, another := "", prefix+`it gives another version: "v2\n"`

		if slices.Contains(own, name) {
			missing = prefix + "it's missing or can't run"
		}

		if name == vendor {
			another = ""
		}

		for _, fault := range []struct {
			broken script
			want   string
		}{
			{script{"", 0}, missing},
			{script{"echo v1; exit 1", programMode}, prefix + "try FOLDER/" + name + ": exit status 1"},
			{script{"echo v2", programMode}, another},
		} {
			scripts := maps.Clone(release)
			scripts[name] = fault.broken

			if got := try(t, scripts); got != fault.want {
				t.Errorf("%s %q: %q, want %q", name, fault.broken.body, got, fault.want)
			}
		}
	}
}

func TestTryProgramsFailsWhenOutputStaysOpen(t *testing.T) {
	t.Parallel()

	if (host.Driver{}).Executable(mainProgram) != mainProgram {
		t.Skip("a shell script is no program here")
	}

	// The process ends by itself, after the trial has stopped waiting for it.
	got := try(t, map[string]script{
		mainProgram: {"sleep 3 & " + answer, programMode},
		server:      {answer, programMode},
		worker:      {answer, programMode},
		workload:    {answer, programMode},
	})

	want := "afakt of v1: try FOLDER/afakt: exec: WaitDelay expired before I/O complete"
	if got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestTryProgramsWithoutVersion(t *testing.T) {
	t.Parallel()

	err := install(t).Try(t.Context(), release.Current, "v1")
	if err == nil || !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "of v1") {
		t.Errorf("a version that isn't installed: %v", err)
	}
}

// found is what afaktup check writes in an empty home folder.
const found = `echo '{"schema_version":"v1","current":"","updater":"","newest":"v2","update":true}'; `

func TestTryCheck(t *testing.T) {
	t.Parallel()

	if (host.Driver{}).Executable(updater) != updater {
		t.Skip("a shell script is no program here")
	}

	const unchecked = "didn't find and verify"

	for end, want := range map[string]string{
		found + "exit 100":  "",
		found + "exit 1":    "exit status 1",
		"kill -9 $$":        "signal: killed",
		"exit 0":            unchecked, // It does nothing, and reports success.
		found + "exit 0":    unchecked,
		"exit 100":          unchecked,
		"echo {}; exit 100": unchecked,
		`echo '{"schema_version":"v1","current":"v1","updater":"","newest":"v2","update":true}'; exit 100`: unchecked,
	} {
		inst := install(t)
		saved := filepath.Join(inst.State(), "releases", "dev.json")

		// It finds the state in its own home folder, and spoils it there.
		script{
			body: `[ "$*" = "check --json" ] || exit 2
copy=$(find "$HOME" -name dev.json) && [ "$(cat "$copy")" = saved ] || exit 2
echo spoiled >"$copy"
` + end,
			mode: programMode,
		}.write(t, filepath.Join(inst.Folder("v1"), updater))
		write(t, saved, "saved")

		err := inst.Try(t.Context(), release.Updater, "v1")
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", end, err)
		}

		got, readErr := os.ReadFile(saved) //nolint:gosec // The test's own file.
		if readErr != nil || string(got) != "saved" {
			t.Errorf("%s: the state is now %q, %v", end, got, readErr)
		}
	}
}

// The first install has no state yet.
func TestTryCheckWithoutState(t *testing.T) {
	t.Parallel()

	if (host.Driver{}).Executable(updater) != updater {
		t.Skip("a shell script is no program here")
	}

	inst := install(t)
	script{body: found + "exit 100", mode: programMode}.
		write(t, filepath.Join(inst.Folder("v1"), updater))
	check(t, inst.Try(t.Context(), release.Updater, "v1"))
}
