// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktdistribtest"
	hostprograms "go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// world is a computer that gets its releases from a site.
type world struct {
	*testing.T

	site       *afaktdistribtest.Site
	standin    string // The program that plays afaktup.
	played     string // The program that plays each other one.
	home, root string // The user's home folder, and afaktup-next's own.
	bin        string // afaktup-next's folder for commands.
	inPlace    bool   // That folder is the link to the current version.
	present    hostprograms.Folders
	folder     string // What the stand-in reads, and where it counts its starts.
	env        []string
}

// built reads the program that Bazel names in variable.
func built(t *testing.T, variable string) string {
	t.Helper()

	path := testutil.Binary(t, os.Getenv(variable))

	content, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func newWorld(t *testing.T) *world {
	t.Helper()

	site, home, folder := afaktdistribtest.New(t), t.TempDir(), t.TempDir()
	standin, played := built(t, "STANDIN"), built(t, "PROGRAM")

	env := map[string]string{
		"HOME": home, "XDG_DATA_HOME": "", "LOCALAPPDATA": home,
		"STANDIN_FOLDER": folder, "STANDIN_LIST": site.List,
	}
	folders, err := hostprograms.New().Folders(func(name string) (string, bool) {
		return env[name], env[name] != ""
	})
	nextRoot := filepath.Join(filepath.Dir(folders.Root), filepath.Base(folders.Root)+"-next")
	nextBin := filepath.Join(nextRoot, "bin")

	// Windows has the programs in the link to the current version.
	inPlace := filepath.Dir(folders.Commands) == folders.Root
	if inPlace {
		nextBin = filepath.Join(nextRoot, filepath.Base(folders.Commands))
	}

	err = errors.Join(err, os.Mkdir(filepath.Join(folder, "starts"), 0o700),
		os.WriteFile(filepath.Join(folder, "root.json"), site.Root, 0o600),
		os.WriteFile(filepath.Join(folder, "ca.pem"), site.Authority, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	here := &world{
		T: t, site: site, standin: standin, played: played,
		home: home, root: nextRoot, bin: nextBin, inPlace: inPlace,
		present: folders, folder: folder, env: os.Environ(),
	}
	for name, value := range env {
		here.env = append(here.env, name+"="+value)
	}

	return here
}

const (
	afaktName   = "afakt"
	updaterName = "updater"
)

// exe is the file name of a program.
func exe(name string) string { return hostprograms.New().Executable(name) }

// programs are the programs of each bundle, beside the stand-in as afaktup.
func programs() []string {
	return []string{afaktName, "afakt-server", "afakt-worker", "afakt-workload"}
}

// firstStarts are what a first install starts: itself, each program, the new
// afaktup on trial, and what an install starts.
func (w *world) firstStarts() []string {
	return append(append(programs(), "afaktup-check---json"), w.installStarts()...)
}

// installStarts are what an install starts without anything on trial. Where the
// commands are the current version, it starts afakt through that link.
func (w *world) installStarts() []string {
	if w.inPlace {
		return []string{"afaktup-install", afaktName}
	}

	return []string{"afaktup-install"}
}

// updateStarts are what one update to a new release starts: the run itself,
// --version of each of the four other programs, and check --json of the new
// afaktup on trial.
func updateStarts() []string {
	return append(programs(), "afaktup-check---json", "afaktup-update")
}

// publish releases the next version. Each of its programs records its start. A
// fault is "forged" for a wrong signature, or the name of a program and what it
// does: "broken" fails, "kill" ends the afaktup that tries it, and an "idle"
// afaktup does nothing and reports success.
func (w *world) publish(faults ...string) string {
	w.Helper()

	version := w.site.Next()
	bundle := map[string]string{"LICENSE": "license", exe("afaktup"): w.standin, "version": version}

	for _, name := range programs() {
		bundle[exe(name)] = w.played
	}

	for _, fault := range faults {
		name, does, found := strings.Cut(fault, " ")

		switch {
		case !found:
		case name == "afaktup":
			bundle["version"] += " " + does
		default:
			err := os.WriteFile(filepath.Join(w.folder, version+"."+name), []byte(does), 0o600)
			if err != nil {
				w.Fatal(err)
			}
		}
	}

	return w.site.Publish(w, bundle, slices.Contains(faults, "forged")).Version
}

func (w *world) program(path string, args ...string) *exec.Cmd {
	ctx, cancel := context.WithTimeout(w.Context(), time.Minute)
	w.Cleanup(cancel)

	command := exec.CommandContext(ctx, path, args...) //nolint:gosec // The test's own programs.
	command.Env = w.env

	return command
}

// first installs with an afaktup from somewhere else, as after a first download.
func (w *world) first() *exec.Cmd {
	w.Helper()

	folder := w.TempDir()
	path := filepath.Join(folder, exe("afaktup"))

	// A program that another test starts meanwhile would keep this file open for
	// writing, and then Linux can refuse to run it: "text file busy".
	syscall.ForkLock.RLock()

	written := os.WriteFile(path, []byte(w.standin), 0o700) //nolint:gosec // It has to run.

	syscall.ForkLock.RUnlock()

	err := errors.Join(written,
		os.WriteFile(filepath.Join(folder, "version"), []byte("first"), 0o600))
	if err != nil {
		w.Fatal(err)
	}

	return w.program(path, "install")
}

// run checks the exit status, and that the output has want. It returns the output.
func (w *world) run(command *exec.Cmd, code int, want string) string {
	w.Helper()

	return w.finish(command, w.start(command), code, want)
}

// start starts command, and returns where its output goes.
func (w *world) start(command *exec.Cmd) *bytes.Buffer {
	w.Helper()

	var out bytes.Buffer

	command.Stdout, command.Stderr = &out, &out

	err := command.Start()
	if err != nil {
		w.Fatal(err)
	}

	return &out
}

// finish is the rest of run, after start.
func (w *world) finish(command *exec.Cmd, out *bytes.Buffer, code int, want string) string {
	w.Helper()

	err := command.Wait()
	if command.ProcessState.ExitCode() != code || !strings.Contains(out.String(), want) {
		w.Fatalf("%v: %v, %s; want %d, %s", command.Args[1:], err, out, code, want)
	}

	return out.String()
}

// installed is the afaktup that the timer runs.
func (w *world) installed() string {
	return filepath.Join(w.root, updaterName, exe("afaktup"))
}

// update runs the installed afaktup, as the timer does.
func (w *world) update(code int, want string) string {
	w.Helper()

	return w.run(w.program(w.installed(), "update"), code, want)
}

// waitingUpdate starts an update that has to wait for the lock. The function that
// it returns waits for its end, and checks that it succeeds with version.
func (w *world) waitingUpdate(version string) func() {
	w.Helper()

	var out strings.Builder

	command := w.program(w.installed(), "update")
	command.Stdout = &out

	stderr, err := command.StderrPipe()
	if err == nil {
		err = command.Start()
	}

	if err != nil {
		w.Fatal(err)
	}

	w.Cleanup(func() { _ = errors.Join(command.Process.Kill(), command.Wait()) })

	said := bufio.NewReader(stderr)

	line, err := said.ReadString('\n')
	if !strings.Contains(line, "waiting for another afaktup") {
		w.Fatalf("it didn't wait: %q, %v", line, err)
	}

	return func() {
		w.Helper()

		rest, readErr := io.ReadAll(said)

		err := errors.Join(readErr, command.Wait())
		if err != nil || out.String() != version+"\n" {
			w.Errorf("update: %v, %q, %s", err, &out, rest)
		}
	}
}

// endWait puts the next try of a failed release into the past, in place of a real
// wait. Deleting the record would also forget how often it failed.
func (w *world) endWait() {
	w.Helper()

	record, path := map[string]any{}, filepath.Join(w.root, "state", "last-run.json")

	data, err := os.ReadFile(filepath.Clean(path))
	if err == nil {
		err = json.Unmarshal(data, &record)
	}

	if err != nil || record["retry_at"] == nil {
		w.Fatalf("no wait to end: %v, %s", err, data)
	}

	record["retry_at"] = record["last_run"]

	data, err = json.Marshal(record)

	err = errors.Join(err, os.WriteFile(path, data, 0o600))
	if err != nil {
		w.Fatal(err)
	}
}

func (w *world) links(current, updater string) {
	w.Helper()

	for link, want := range map[string]string{"current": current, updaterName: updater} {
		if got := w.linked(link); got != want {
			w.Errorf("%s leads to %q, want %q", link, got, want)
		}
	}
}

// expect checks both links and the versions, and that nothing is left over.
func (w *world) expect(current, updater string, versions ...string) {
	w.Helper()

	w.links(current, updater)

	if got := w.names(filepath.Join(w.root, "versions")); !slices.Equal(got, versions) {
		w.Errorf("versions %v, want %v", got, versions)
	}

	if left := w.names(filepath.Join(w.root, "staging")); len(left) > 0 {
		w.Errorf("left in staging: %v", left)
	}
}

// linked returns the version that link leads to, or nothing without the link.
func (w *world) linked(link string) string {
	w.Helper()

	target, err := os.Readlink(filepath.Join(w.root, link))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}

	if err != nil {
		w.Fatal(err)
	}

	return filepath.Base(target)
}

func (w *world) names(folder string) []string {
	w.Helper()

	entries, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		w.Fatal(err)
	}

	found := make([]string, 0, len(entries))
	for _, entry := range entries {
		found = append(found, entry.Name())
	}

	return found
}

// started checks which programs started since the last call, and how often. A
// copy that starts copies shows here.
func (w *world) started(want ...string) {
	w.Helper()

	found := w.names(filepath.Join(w.folder, "starts"))
	for index, name := range found {
		found[index], _, _ = strings.Cut(name, ".")
	}

	w.clear()
	slices.Sort(found)
	slices.Sort(want)

	if !slices.Equal(found, want) {
		w.Errorf("started %v, want %v", found, want)
	}
}

// clear forgets the starts so far.
func (w *world) clear() {
	w.Helper()

	folder := filepath.Join(w.folder, "starts")

	err := errors.Join(os.RemoveAll(folder), os.Mkdir(folder, 0o700))
	if err != nil {
		w.Fatal(err)
	}
}
