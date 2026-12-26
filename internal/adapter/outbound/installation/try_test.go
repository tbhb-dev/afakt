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

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/driver/programs/host"
)

// A script stands for a program, so that no test starts a copy of itself.
type script struct {
	body string
	mode os.FileMode
}

func (s script) write(t *testing.T, path string) {
	t.Helper()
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

	err := inst.TryPrograms(t.Context(), "v1")
	if err != nil {
		return strings.ReplaceAll(err.Error(), folder, "FOLDER")
	}

	return ""
}

func TestTryPrograms(t *testing.T) {
	t.Parallel()

	const afakt, workload, more = "afakt", "afakt-workload", "afakt-more"

	if (host.Driver{}).Executable(afakt) != afakt {
		t.Skip("a shell script is no program here")
	}

	works, missing := script{"echo v1", programMode}, script{"", 0}
	foreign := script{"echo cloud-hypervisor v55.0", programMode}

	for name, test := range map[string]struct {
		change map[string]script
		want   string
	}{
		"complete": {nil, ""},
		"one more": {map[string]script{more: {`[ "$*" = --version ] && echo v1`, programMode}}, ""},
		"a foreign one": {map[string]script{"cloud-hypervisor": foreign}, ""},
		"one more with a wrong answer": {
			map[string]script{more: {"echo v2", programMode}},
			`afakt-more of v1: it gives another version: "v2\n"`,
		},
		"one more with a line after its version": {
			map[string]script{more: {"echo v1; echo more", programMode}},
			`afakt-more of v1: it gives another version: "v1\nmore\n"`,
		},
		"broken afakt": {
			map[string]script{afakt: {"echo v1; echo no memory >&2; exit 3", programMode}},
			`afakt of v1: try FOLDER/afakt: exit status 3: "no memory"`,
		},
		"no afakt": {
			map[string]script{afakt: missing}, "afakt of v1: it's missing or can't run",
		},
		"no afakt-workload": {
			map[string]script{workload: missing}, "afakt-workload of v1: it's missing or can't run",
		},
		"afakt-workload without its execute bit": {
			map[string]script{workload: {works.body, fileMode}},
			"afakt-workload of v1: it's missing or can't run",
		},
	} {
		// Starting afaktup or the README, or the folder beside them, fails each case.
		scripts := map[string]script{
			afakt: works, workload: works,
			updater: {"exit 1", programMode}, "README": {"exit 1", fileMode},
		}
		maps.Copy(scripts, test.change)

		if got := try(t, scripts); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}

	t.Run("drawn sets", tryDrawnPrograms)
}

// Whatever a version holds, its trial fails exactly if a program of afakt is wrong
// or a needed one is missing, and it never blames another program.
//
// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/adapter/outbound/installation:installation_test \
//	  --test_arg=-rapid.seed=SEED
func tryDrawnPrograms(t *testing.T) {
	t.Helper()

	// The scripts are written once and then linked, because Linux can refuse to
	// run a file that was just written.
	const missing, works = "missing", "works"

	written := t.TempDir()

	syscall.ForkLock.RLock()

	for state, script := range map[string]script{
		works:              {"echo v1", programMode},
		"wrong":            {"echo cloud-hypervisor v55.0", programMode},
		"broken":           {"exit 3", programMode},
		"can't be started": {"echo v1", fileMode},
	} {
		script.write(t, filepath.Join(written, state))
	}

	syscall.ForkLock.RUnlock()

	states := rapid.SampledFrom([]string{works, works, works, missing, "wrong", "broken", "can't be started"})
	inst := install(t)
	folder := inst.Folder("v1")

	rapid.Check(t, func(run *rapid.T) {
		err := errors.Join(os.RemoveAll(folder), os.MkdirAll(folder, folderMode))
		culprits := []string{}

		for _, name := range []string{
			"afakt", "afakt-workload", "afakt-server", updater, "cloud-hypervisor", "not-afakt",
		} {
			state := states.Draw(run, name)
			if state != missing {
				err = errors.Join(err,
					os.Link(filepath.Join(written, state), filepath.Join(folder, name)))
			}

			needed := name == "afakt" || name == "afakt-workload"
			absent := state == missing || state == "can't be started"
			ours := strings.HasPrefix(name, "afakt") && name != updater

			if needed && absent || ours && !absent && state != works {
				culprits = append(culprits, name)
			}
		}

		if err != nil {
			run.Fatal(err)
		}

		err = inst.TryPrograms(run.Context(), "v1")

		blamed := ""
		if err != nil {
			blamed, _, _ = strings.Cut(err.Error(), " of v1: ")
		}

		if (err == nil) != (len(culprits) == 0) || err != nil && !slices.Contains(culprits, blamed) {
			run.Fatalf("culprits %v, but %v", culprits, err)
		}
	})
}

func TestTryProgramsWithoutVersion(t *testing.T) {
	t.Parallel()

	err := install(t).TryPrograms(t.Context(), "v1")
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

		err := inst.TryCheck(t.Context(), "v1")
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
	check(t, inst.TryCheck(t.Context(), "v1"))
}
