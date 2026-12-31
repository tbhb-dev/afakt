// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStandInFailsUnlessATestStartsIt(t *testing.T) {
	t.Parallel()

	here := newWorld(t)
	first := here.first()

	lone := here.program(first.Path, "version")
	lone.Env = []string{"HOME=" + here.home, "LOCALAPPDATA=" + here.home}
	here.run(lone, 1, "only afaktup's end-to-end test")

	unlisted := here.program(first.Path, "version")
	unlisted.Env = append(unlisted.Env, "STANDIN_LIST=")
	here.run(unlisted, 1, "only afaktup's end-to-end test")

	// The 100th start runs, and the next one doesn't.
	starts := filepath.Join(here.folder, "starts")

	here.clear()

	var err error

	for number := range 99 {
		err = errors.Join(err,
			os.WriteFile(filepath.Join(starts, fmt.Sprintf("x.%d", number)), nil, 0o600))
	}

	if err != nil {
		t.Fatal(err)
	}

	here.run(here.program(first.Path, "version"), 0, "first")
	here.run(here.program(first.Path, "version"), 1, "too many programs started")

	here.clear()

	err = os.Remove(filepath.Join(filepath.Dir(first.Path), "version"))
	if err != nil {
		t.Fatal(err)
	}

	here.run(here.program(first.Path, "version"), 1, "find the version")
}

func TestInstall(t *testing.T) {
	t.Parallel()

	here := newWorld(t)
	here.run(here.first(), 1, "release list") // Nothing is listed yet.
	here.started("afaktup-install")

	one := here.publish()
	here.run(here.first(), 0, one)
	here.expect(one, one, one)
	here.started(here.firstStarts()...)

	afakt := filepath.Join(here.bin, "afakt")
	here.run(here.program(afakt), 0, one)
	here.started("afakt")

	// A second install repairs the first.
	err := os.Remove(filepath.Join(here.root, "versions", one, exe(afaktName)))
	if err != nil {
		t.Fatal(err)
	}

	here.run(here.program(filepath.Join(here.bin, "afaktup"), "install"), 0, one)
	here.started(here.installStarts()...) // Both links are current, so nothing is on trial.
	here.run(here.program(afakt), 0, one)
}

// The registry goes away at its first request, then at its second, and so on,
// until an install needs no more. The next install always finishes what the failed
// one left. A drop during the trial of the new afaktup leaves afakt runnable.
func TestInstallAfterADrop(t *testing.T) {
	t.Parallel()

	var (
		here    = newWorld(t)
		one     = here.publish()
		left    atomic.Int64 // Requests that the registry still answers.
		halfway bool
	)

	here.site.SetIntercept(func(http.ResponseWriter, *http.Request, []byte) bool {
		if left.Add(-1) < 0 {
			panic(http.ErrAbortHandler)
		}

		return false
	})

	for answered := int64(0); ; answered++ {
		err := errors.Join(os.RemoveAll(here.home), os.Mkdir(here.home, 0o700))
		if err != nil {
			t.Fatal(err)
		}

		left.Store(answered)

		failed := here.first()

		out, runErr := failed.CombinedOutput()
		if runErr == nil {
			break
		}

		left.Store(math.MaxInt64)

		bin := here.bin
		if here.linked("current") == one && here.linked("updater") == "" {
			halfway = true

			here.expectAfaktOnly(bin, one, string(out))
		}

		if code := failed.ProcessState.ExitCode(); code != 1 {
			t.Errorf("after %d requests: exit status %d, %s", answered, code, out)
		}

		here.run(here.first(), 0, one)
		here.expect(one, one, one)
		here.run(here.program(filepath.Join(bin, "afakt")), 0, one)
		here.clear()
	}

	if !halfway {
		t.Error("no drop left an install halfway, so none came during the trial")
	}
}

func (w *world) expectAfaktOnly(bin, version, stderr string) {
	w.Helper()

	// Where the commands are the current version, all its programs are there.
	want := []string{afaktName}
	if w.inPlace {
		want = w.names(filepath.Join(w.root, "versions", version))
	}

	commands := w.names(bin)
	if !slices.Equal(commands, want) ||
		!strings.Contains(stderr, "try afaktup check of") {
		w.Fatalf("commands %v, stderr %s", commands, stderr)
	}

	w.run(w.program(filepath.Join(bin, "afakt")), 0, version)
}

func TestUpdateReportsRetryWait(t *testing.T) {
	t.Parallel()

	here := newWorld(t)
	one := here.publish()
	here.run(here.first(), 0, one)

	next := here.publish()
	retry := time.Now().UTC().Add(5 * time.Minute)
	record := fmt.Sprintf(`{"error":"broken update","release":%q,"retry_at":%q}`,
		next, retry.Format(time.RFC3339))

	err := os.WriteFile(filepath.Join(here.root, "state", "last-run.json"), []byte(record), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	command := here.program(filepath.Join(here.bin, "afaktup"), "update")
	command.Env = append(command.Env, "TZ=UTC")
	here.run(command, 1, "tries again in 5 minutes, at "+retry.Format("15:04 UTC"))
}

// An update runs with nobody there. It moves both versions, and leaves the commands
// in ~/.local/bin as a person left them. Windows has no commands of their own to
// leave: there, the commands are the current version.
func TestUpdateLeavesCommands(t *testing.T) {
	t.Parallel()

	for name, theirs := range map[string]string{"removed": "", "a file of their own": "x"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			here := newWorld(t)
			one := here.publish()
			here.run(here.first(), 0, one)

			bin := here.bin

			if !here.inPlace {
				here.replaceCommand(theirs)
			}

			next := here.publish()
			update := here.program(filepath.Join(bin, "afaktup"), "update")

			// The folder isn't on the test's PATH, and only an install says so.
			out, err := update.CombinedOutput()
			if err != nil || !strings.Contains(string(out), next) ||
				strings.Contains(string(out), "PATH") {
				t.Fatalf("update: %v, %s", err, out)
			}

			here.expect(next, next, one, next)

			if here.inPlace {
				here.run(here.program(filepath.Join(bin, afaktName)), 0, next)

				return
			}

			content, err := fs.ReadFile(os.DirFS(bin), afaktName)
			if string(content) != theirs || errors.Is(err, os.ErrNotExist) != (theirs == "") {
				t.Errorf("afakt now has %q: %v", content, err)
			}
		})
	}
}

// replaceCommand removes the command afakt, and puts a file with content in its
// place unless content is empty.
func (w *world) replaceCommand(content string) {
	w.Helper()

	afakt := filepath.Join(w.bin, afaktName)

	err := os.Remove(afakt)
	if content != "" {
		err = errors.Join(err, os.WriteFile(afakt, []byte(content), 0o600))
	}

	if err != nil {
		w.Fatal(err)
	}
}

func TestForeignFile(t *testing.T) {
	t.Parallel()

	here := newWorld(t)
	one := here.publish()

	// Where the commands are the current version, a file in that link's place is
	// in the way, and elsewhere one in a command's place.
	theirs := filepath.Join(here.bin, afaktName)
	if here.inPlace {
		theirs = here.bin
	}

	err := errors.Join(os.MkdirAll(filepath.Dir(theirs), 0o700),
		os.WriteFile(theirs, []byte("x"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	here.run(here.first(), 1, theirs)

	content, err := os.ReadFile(theirs) //nolint:gosec // The test's own file.
	if err != nil || string(content) != "x" || len(here.site.Downloads()) > 0 {
		t.Errorf("it touched %q or downloaded something: %v", content, err)
	}

	here.started("afaktup-install")

	// Without the file in the way, the same command works.
	err = os.Remove(theirs)
	if err != nil {
		t.Fatal(err)
	}

	here.run(here.first(), 0, one)
	here.expect(one, one, one)
	here.run(here.program(filepath.Join(here.bin, afaktName)), 0, one)
}
