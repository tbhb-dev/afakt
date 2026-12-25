// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasetest"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
)

// world is a computer that gets its releases from a site.
type world struct {
	*testing.T

	site       *releasetest.Site
	standin    string // The program that plays afaktup.
	home, root string // The user's home folder, and afaktup's own.
	folder     string // What the stand-in reads, and where it counts its starts.
	env        []string
}

func newWorld(t *testing.T) *world {
	t.Helper()

	site, home, folder := releasetest.New(t), t.TempDir(), t.TempDir()
	//nolint:gosec // Bazel names it.
	standin, err := os.ReadFile(os.Getenv("STANDIN"))

	env := map[string]string{
		"HOME": home, "XDG_DATA_HOME": "", "STANDIN_FOLDER": folder, "STANDIN_LIST": site.List,
	}
	folders, foldersErr := host.Driver{}.Folders(func(name string) (string, bool) {
		return env[name], env[name] != ""
	})

	err = errors.Join(err, foldersErr, os.Mkdir(filepath.Join(folder, "starts"), 0o700),
		os.WriteFile(filepath.Join(folder, "root.json"), site.Root, 0o600),
		os.WriteFile(filepath.Join(folder, "ca.pem"), site.Authority, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	here := &world{
		T: t, site: site, standin: string(standin), home: home, root: folders.Root,
		folder: folder, env: os.Environ(),
	}
	for name, value := range env {
		here.env = append(here.env, name+"="+value)
	}

	return here
}

// programs are the shell scripts of each bundle, beside the stand-in as afaktup.
func programs() []string {
	return []string{"afakt", "afakt-server", "afakt-worker", "afakt-workload"}
}

// firstStarts are what a first install starts: itself, each script, and the new
// afaktup on trial.
func firstStarts() []string {
	return append(programs(), "afaktup-check---json", "afaktup-install")
}

// publish releases the next version. Each of its programs records its start.
func (w *world) publish() string {
	w.Helper()

	version := w.site.Next()
	files := map[string]string{"LICENSE": "license", "afaktup": w.standin, "version": version}

	for _, name := range programs() {
		files[name] = "#!/bin/sh\n: >\"$STANDIN_FOLDER/starts/" + name + ".$$\"\necho " + version + "\n"
	}

	return w.site.Publish(w, files, false).Version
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
	path := filepath.Join(folder, "afaktup")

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

// run checks the exit status, and that the output has want.
func (w *world) run(command *exec.Cmd, code int, want string) {
	w.Helper()

	out, err := command.CombinedOutput()
	if command.ProcessState == nil || command.ProcessState.ExitCode() != code ||
		!strings.Contains(string(out), want) {
		w.Fatalf("%v: %v, %s; want %d, %s", command.Args[1:], err, out, code, want)
	}
}

// expect checks both links and the versions, and that nothing is left over.
func (w *world) expect(current, updater string, versions ...string) {
	w.Helper()

	for link, want := range map[string]string{"current": current, "updater": updater} {
		if got := w.linked(link); got != want {
			w.Errorf("%s leads to %q, want %q", link, got, want)
		}
	}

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
