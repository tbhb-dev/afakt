// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/vendortool"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	testkit "go.tbhb.dev/afakt/internal/platform/testutil"
)

const (
	fixtureMode   = 0o700
	privateMarker = "private-fixture-text"
	homeName      = "HOME"
)

func vendor(t *testing.T) vendortool.Vendor {
	t.Helper()

	answer := regexp.MustCompile(`(v?[^ ]+) \(fixture\)`)

	return vendortool.Vendor{
		Name:    standIn,
		Folders: []string{t.TempDir(), t.TempDir()},
		Answer:  answer,
		Oldest:  "v1.2.3",
		Before:  "v2.0.0",
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// unixPaths reports whether this computer's absolute paths start with a slash, as on macOS
// and Linux. On Windows, they start with a drive.
func unixPaths() bool { return filepath.IsAbs("/bin/sh") }

// program is the file name of a program that has name on this system.
func program(name string) string { return programs.New().Executable(name) }

// say sets what the stand-in in folder does when asked for its version.
func say(t *testing.T, folder, play string) {
	t.Helper()

	must(t, os.WriteFile(filepath.Join(folder, playFile), []byte(play), recordMode))
}

// stand puts a stand-in in folder that does play when asked for its version, and returns
// its path.
func stand(t *testing.T, folder, play string) string {
	t.Helper()

	path := filepath.Join(folder, program(standIn))
	testkit.CopyTestProgram(t, path)
	say(t, folder, play)

	return path
}

// linkFolder makes link lead to the folder target: with a symbolic link, or on Windows with
// a junction, which needs no right and which installers make.
func linkFolder(t *testing.T, target, link string) {
	t.Helper()

	if unixPaths() {
		must(t, os.Symlink(target, link))

		return
	}

	cmd := exec.CommandContext(t.Context(), "cmd")
	cmd.Args = append(cmd.Args, "/c", "mklink", "/J", link, target)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}

func requireCode(t *testing.T, err error, code secrets.Code) {
	t.Helper()

	failure, ok := errors.AsType[*secrets.Error](err)
	if !ok || failure.Code != code || strings.Contains(err.Error(), privateMarker) {
		t.Fatalf("want redacted %s, got %v", code, err)
	}
}

// Claude Code's installer puts its program in the same folder of a home on every system.
func TestFindInstallFolders(t *testing.T) {
	t.Parallel()

	spec, person := vendor(t), t.TempDir()
	spec.Name = installed
	spec.Folders = vendortool.InstallFolders(person)

	bin := filepath.Join(person, ".local", "bin")
	must(t, os.MkdirAll(bin, fixtureMode))
	testkit.CopyTestProgram(t, filepath.Join(bin, program(installed)))

	_, err := spec.Find(t.Context(), t.TempDir())
	must(t, err)
}

// Codex's installer leads to its program through two linked folders. afakt runs the file
// that they lead to, so a new release doesn't change what was checked.
func TestFindThroughLinkedFolders(t *testing.T) {
	t.Parallel()

	spec, root := vendor(t), t.TempDir()
	release := filepath.Join(root, "releases", "one")
	current, visible := filepath.Join(root, "current"), filepath.Join(root, "visible")

	must(t, os.MkdirAll(filepath.Join(release, "bin"), fixtureMode))
	path := stand(t, filepath.Join(release, "bin"), "out 1.2.3 (fixture)")
	linkFolder(t, release, current)
	linkFolder(t, filepath.Join(current, "bin"), visible)

	spec.Folders = []string{visible}
	tool, err := spec.Find(t.Context(), t.TempDir())
	must(t, err)

	want, err := programs.Real(path)
	must(t, err)

	if tool.Path() != want {
		t.Errorf("tool = %q, want %q", tool.Path(), want)
	}
}

// Windows runs a .cmd or .ps1 file through a shell, so afakt runs neither.
func TestFindRunsNoShim(t *testing.T) {
	t.Parallel()

	spec, home := vendor(t), t.TempDir()

	for _, name := range []string{standIn + ".cmd", standIn + ".ps1", standIn + ".bat"} {
		testkit.CopyTestProgram(t, filepath.Join(spec.Folders[0], name))
	}

	_, err := spec.Find(t.Context(), home)
	requireCode(t, err, secrets.ToolMissing)

	// A link with the program's name that leads to such a file.
	must(t, os.Symlink(
		filepath.Join(spec.Folders[0], standIn+".cmd"),
		filepath.Join(spec.Folders[1], program(standIn)),
	))

	_, err = spec.Find(t.Context(), home)
	if unixPaths() {
		must(t, err) // Here, a file's name says nothing about how it runs.
	} else {
		requireCode(t, err, secrets.ToolUntested)
	}
}

func TestFind(t *testing.T) {
	t.Parallel()

	spec, home := vendor(t), t.TempDir()

	_, err := spec.Find(t.Context(), home)
	requireCode(t, err, secrets.ToolMissing)

	stand(t, spec.Folders[1], "out v1.9.0 (fixture)")
	path := stand(t, spec.Folders[0], "")

	for _, play := range []string{
		"out 1.2.2 (fixture)",
		"out 2.0.0 (fixture)",
		"out 1.2.3 (fixture) " + privateMarker,
	} {
		say(t, spec.Folders[0], play)
		_, err = spec.Find(t.Context(), home)
		requireCode(t, err, secrets.ToolUntested)
	}

	// Who else can write to the program doesn't count, only that it's a file, and its version.
	for play, want := range map[string]secrets.Code{
		"out 2.0.0 (fixture)": secrets.ToolUntested,
		"out 1.2.3 (fixture)": "",
	} {
		say(t, spec.Folders[0], play)
		//nolint:gosec // A program that the group and others can write to.
		must(t, os.Chmod(path, 0o777))

		tool, err := spec.Find(t.Context(), home)
		if want != "" {
			requireCode(t, err, want)
		} else if err != nil || filepath.Base(tool.Path()) != filepath.Base(path) {
			t.Fatalf("a program that others can write to: %q, %v", tool.Path(), err)
		}
	}

	must(t, os.Remove(path))
	must(t, os.Mkdir(path, fixtureMode))
	_, err = spec.Find(t.Context(), home)
	requireCode(t, err, secrets.ToolUntested)
}

// The version can come late, from a child of the tool, and then it still counts. Without one, the
// error doesn't blame the version. The silent child holds the output open until afakt ends it.
func TestFindWaits(t *testing.T) {
	t.Parallel()

	const silent = "tool-failed: fixture didn't say its version"

	for play, want := range map[string]string{
		"late 1.2.3 (fixture)":  "",
		"hold":                  "tool-failed: the tool didn't answer in time",
		"exit 0":                silent,
		"exit 1":                silent,
		"fail " + privateMarker: silent,
	} {
		t.Run(play, func(t *testing.T) {
			t.Parallel()

			spec := vendor(t)
			stand(t, spec.Folders[0], play)

			got := ""

			_, err := spec.Find(t.Context(), t.TempDir())
			if err != nil {
				got = err.Error()
			}

			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func fixture(t *testing.T) (vendortool.Tool, string) {
	t.Helper()

	spec, home := vendor(t), t.TempDir()
	path := filepath.Join(spec.Folders[0], program(standIn))

	must(t, os.Symlink(stand(t, t.TempDir(), "out 1.2.3 (fixture)"), path))
	stand(t, spec.Folders[1], "out v1.9.0 (fixture)")
	tool, err := spec.Find(t.Context(), home)
	must(t, err)
	must(t, os.Remove(path))

	return tool, home
}

// The tool gets a folder of its own as its user's, by every name that leads a program to
// one, and nothing else of the server's environment.
func TestOutput(t *testing.T) {
	person := t.TempDir()
	tool, home := fixture(t)

	for _, name := range []string{
		homeName, "USERPROFILE", "APPDATA", "LOCALAPPDATA", "CODEX_HOME",
		"XDG_CONFIG_HOME", "XDG_CACHE_HOME",
	} {
		t.Setenv(name, person)
	}

	t.Setenv("PARENT_PRIVATE", privateMarker)

	out, status, err := tool.Output(t.Context(), home, []string{"EXTRA=" + home}, inspectMode)
	if string(out) != "ok\n" || status != 7 || err != nil {
		t.Fatalf("unexpected output or status: %q, %d, %v", out, status, err)
	}

	checkReport(t, home, person)

	_, _, err = tool.Output(t.Context(), home, nil, overflowMode)
	requireCode(t, err, secrets.ToolFailed)
	must(t, os.RemoveAll(filepath.Join(home, processFile)))
	must(t, os.Mkdir(filepath.Join(home, processFile), fixtureMode))
	_, _, err = tool.Output(t.Context(), home, nil, waitMode)
	requireCode(t, err, secrets.ToolFailed)
}

func checkReport(t *testing.T, home, person string) {
	t.Helper()

	//nolint:gosec // The stand-in wrote it.
	data, err := os.ReadFile(filepath.Join(home, reportName))
	must(t, err)

	var got report

	must(t, json.Unmarshal(data, &got))
	checkEnvironment(t, got.Env, person)

	// Where the program finds its user's folders.
	for _, folder := range []string{got.Home, got.Temporary, got.Settings, got.Cache} {
		inside, err := filepath.Rel(home, folder)
		if err != nil || !filepath.IsLocal(inside) {
			t.Errorf("%q isn't in the home %q", folder, home)
		}
	}

	work, workErr := os.Stat(filepath.Join(home, "work"))
	folder, folderErr := os.Stat(got.Folder)

	if errors.Join(workErr, folderErr) != nil || !os.SameFile(work, folder) || !got.NoInput {
		t.Errorf("ran in %q with input %t", got.Folder, !got.NoInput)
	}
}

func checkEnvironment(t *testing.T, env []string, person string) {
	t.Helper()

	want := []string{"EXTRA", homeName, "LANG", "PATH", "TMPDIR"}
	if !unixPaths() {
		want = []string{
			"APPDATA", "CODEX_HOME", "EXTRA", homeName, "HOMEDRIVE", "HOMEPATH", "LANG",
			"LOCALAPPDATA", "PATH", "SystemRoot", "TEMP", "TMP", "USERPROFILE",
		}
	}

	names := make([]string, 0, len(env))

	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		names = append(names, name)

		if strings.Contains(entry, person) || strings.Contains(entry, privateMarker) {
			t.Errorf("the tool got the server's %q", entry)
		}
	}

	slices.Sort(names)

	if !slices.Equal(names, want) {
		t.Errorf("environment: %q, want %q", names, want)
	}
}

// The tool of a child has ended by itself, and the other one waits. The end of the call doesn't
// wait for the output that the child holds open.
func TestOutputEndsChildren(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		mode    string
		cancels bool
	}{{childName, false}, {childName, true}, {waitMode, true}} {
		t.Run(fmt.Sprint(test), func(t *testing.T) {
			t.Parallel()
			tool, home := fixture(t)

			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()

			done := make(chan error, 1)

			go func() {
				out, _, err := tool.Output(ctx, home, nil, test.mode)
				if err == nil && string(out) != "ok\n" {
					err = errors.New("the output is " + string(out)) //nolint:err113 // Only here.
				}

				done <- err
			}()

			pid := childPID(ctx, t, home)

			if !test.cancels {
				must(t, <-done)
				waitGone(t, pid)

				return
			}

			began := time.Now()

			cancel()
			requireCode(t, <-done, secrets.Cancelled)

			if took := time.Since(began); took > waitLimit {
				t.Errorf("the end took %s", took)
			}

			waitGone(t, pid)
		})
	}
}

func childPID(ctx context.Context, t *testing.T, home string) int {
	t.Helper()

	ticker := time.NewTicker(pollPause)
	defer ticker.Stop()

	for ctx.Err() == nil {
		//nolint:gosec // This file is written by the test fixture.
		data, err := os.ReadFile(filepath.Join(home, childName))

		pid, parseErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if err == nil && parseErr == nil && pid > 1 {
			return pid
		}

		<-ticker.C
	}

	t.Fatal("child did not start")

	return 0
}
