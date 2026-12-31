// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/installation"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

// A script stands for a program in a version's folder: a copy of this test that
// does what plays says. Without a mode, there's none, and one that can't run is a
// plain file without the suffix of a program.
type script struct {
	plays installation.Plays
	mode  os.FileMode
}

// player makes copies of this test.
type player struct{ self, master string }

func newPlayer(t *testing.T) player {
	t.Helper()

	self, err := os.Executable()
	check(t, err)

	content, err := os.ReadFile(filepath.Clean(self))
	check(t, err)

	folder := t.TempDir()
	root, err := os.OpenRoot(folder)
	check(t, err)

	defer func() { _ = root.Close() }()

	// A program that another test starts meanwhile would keep this file open for
	// writing, and then Linux can refuse to run it: "text file busy".
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	check(t, root.WriteFile("master", content, programMode))

	return player{self, filepath.Join(folder, "master")}
}

// put makes the program name in folder.
func (p player) put(t *testing.T, folder, name string, script script) {
	t.Helper()

	if script.mode == 0 {
		return
	}

	if script.mode != programMode {
		write(t, filepath.Join(folder, name), "")

		return
	}

	path := filepath.Join(folder, exe(name))
	content, err := json.Marshal(script.plays)
	check(t, errors.Join(err, os.MkdirAll(folder, folderMode), os.Link(p.master, path)))
	write(t, path+".plays", string(content))
}

// exe is the file name of a program.
func exe(name string) string { return programs.New().Executable(name) }

// does is a program that does what set says, and nothing else.
func does(set func(*installation.Plays)) script {
	var plays installation.Plays

	set(&plays)

	return script{plays, programMode}
}

// says is a program that writes these lines.
func says(lines ...string) script {
	return does(func(p *installation.Plays) { p.Stdout = strings.Join(lines, "\n") + "\n" })
}

// ends is a program that writes to its errors, and ends with status.
func ends(status int, stderr string) script {
	return does(func(p *installation.Plays) { p.Stderr, p.Exit = stderr, status })
}

// try makes a version from scripts, and returns the error of its trial.
func try(t *testing.T, scripts map[string]script) string {
	t.Helper()

	inst, player := install(t), newPlayer(t)
	folder := inst.Folder("v1")
	check(t, os.MkdirAll(filepath.Join(folder, "a folder"), folderMode))

	for name, script := range scripts {
		player.put(t, folder, name, script)
	}

	err := inst.Try(t.Context(), release.Current, "v1")
	if err != nil {
		return strings.ReplaceAll(err.Error(), folder, "FOLDER")
	}

	return ""
}

// failed is the error of a trial of the program name.
func failed(name, reason string) string {
	return exe(name) + " of v1: try " + filepath.Join("FOLDER", exe(name)) + ": " + reason
}

// wrong is the error for a program that answers with another version.
func wrong(name, answer string) string {
	return exe(name) + " of v1: it gives another version: " + answer
}

// cannotRun is the error for a program that isn't there as one.
func cannotRun(name string) string { return exe(name) + " of v1: it's missing or can't run" }

func TestTryPrograms(t *testing.T) {
	t.Parallel()

	const afakt, workload, thirdParty = "afakt", "afakt-workload", "cloud-hypervisor"

	var missing script

	works := says("v1")

	for name, test := range map[string]struct {
		change map[string]script
		want   string
	}{
		"complete": {nil, ""},
		"third-party version": {
			map[string]script{thirdParty: does(func(p *installation.Plays) {
				p.Args, p.Stdout = "--version", "cloud-hypervisor v48.0\n"
			})}, "",
		},
		"broken third-party program": {
			map[string]script{thirdParty: ends(3, "no memory\n")},
			failed(thirdParty, `exit status 3: "no memory"`),
		},
		"afakt with a wrong version": {
			map[string]script{afakt: says("v2")}, wrong(afakt, `"v2\n"`),
		},
		"afakt-server with a wrong version": {
			map[string]script{"afakt-server": says("v2")}, wrong("afakt-server", `"v2\n"`),
		},
		"afakt-worker with a wrong version": {
			map[string]script{"afakt-worker": says("v2")}, wrong("afakt-worker", `"v2\n"`),
		},
		"afakt-workload with a line after its version": {
			map[string]script{workload: says("v1", "more")}, wrong(workload, `"v1\nmore\n"`),
		},
		"broken afakt": {
			map[string]script{afakt: ends(3, "no memory\n")},
			failed(afakt, `exit status 3: "no memory"`),
		},
		"no afakt": {
			map[string]script{afakt: missing}, cannotRun(afakt),
		},
		"no afakt-workload": {
			map[string]script{workload: missing}, cannotRun(workload),
		},
		"afakt-workload that can't run": {
			map[string]script{workload: {works.plays, fileMode}}, cannotRun(workload),
		},
	} {
		// Starting afaktup or the README, or the folder beside them, fails each case.
		scripts := map[string]script{
			afakt: works, workload: works,
			updater: ends(1, ""), "README": {ends(1, "").plays, fileMode},
		}
		maps.Copy(scripts, test.change)

		if got := try(t, scripts); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestTryProgramsFailsWhenOutputStaysOpen(t *testing.T) {
	t.Parallel()

	lingers := says("v1")
	lingers.plays.Lingers = newPlayer(t).self

	got := try(t, map[string]script{mainProgram: lingers, "afakt-workload": says("v1")})

	want := failed(mainProgram, "exec: WaitDelay expired before I/O complete")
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
const found = `{"schema_version":"v1","current":"","updater":"","newest":"v2","update":true}` + "\n"

func TestTryCheck(t *testing.T) {
	t.Parallel()

	const unchecked = "didn't find and verify"

	killed := "signal: killed"
	if exe("x") != "x" { // Windows, which has no signals.
		killed = "exit status 1"
	}

	for name, test := range map[string]struct {
		out    string
		exit   int
		killed bool
		want   string
	}{
		"a release":       {found, 100, false, ""},
		"another failure": {found, 1, false, "exit status 1"},
		"killed":          {"", 0, true, killed},
		"does nothing":    {"", 0, false, unchecked}, // It reports success.
		"no status":       {found, 0, false, unchecked},
		"no answer":       {"", 100, false, unchecked},
		"an empty answer": {"{}\n", 100, false, unchecked},
		"an installation": {
			strings.Replace(found, `"current":""`, `"current":"v1"`, 1), 100, false, unchecked,
		},
	} {
		inst := install(t)
		saved := filepath.Join(inst.State(), "releases", "dev.json")

		// It finds the state in its own home folder, and spoils it there.
		newPlayer(t).put(t, inst.Folder("v1"), updater, does(func(p *installation.Plays) {
			p.Args, p.Saved, p.Stdout = "check --json", "dev.json", test.out
			p.Killed, p.Exit = test.killed, test.exit
		}))
		write(t, saved, "saved")

		err := inst.Try(t.Context(), release.Updater, "v1")
		if (err == nil) != (test.want == "") ||
			err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v", name, err)
		}

		got, readErr := os.ReadFile(saved) //nolint:gosec // The test's own file.
		if readErr != nil || string(got) != "saved" {
			t.Errorf("%s: the state is now %q, %v", name, got, readErr)
		}
	}
}

// foundRelease is what a new afaktup says when all is well.
func foundRelease() script {
	return does(func(p *installation.Plays) { p.Stdout, p.Exit = found, 100 })
}

// The first install has no state yet.
func TestTryCheckWithoutState(t *testing.T) {
	t.Parallel()

	inst := install(t)
	newPlayer(t).put(t, inst.Folder("v1"), updater, foundRelease())
	check(t, inst.Try(t.Context(), release.Updater, "v1"))
}

func TestTryCheckUsesNextFolder(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	driver := installation.NextDriver(programs.New())
	folders, err := driver.Folders(func(name string) (string, bool) {
		if name == "HOME" || name == "LOCALAPPDATA" {
			return home, true
		}

		return "", false
	})
	check(t, err)

	inst := installation.New(folders, driver)
	saved := filepath.Join(inst.State(), "releases", "dev.json")
	write(t, saved, "saved")

	next := foundRelease()
	next.plays.Args = "check --json"
	next.plays.Saved = filepath.Base(folders.Root) + "/state/releases/dev.json"
	newPlayer(t).put(t, inst.Folder("v1"), updater, next)

	check(t, inst.Try(t.Context(), release.Updater, "v1"))
}
