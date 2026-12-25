// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// plainCommand runs Git as a person would, but with no settings and no GIT_
// variable of the computer that the test runs on.
func plainCommand(t *testing.T, folder string, args ...string) (string, error) {
	t.Helper()

	//nolint:gosec // The test's own arguments.
	command := exec.CommandContext(t.Context(), "git", args...)
	command.Dir = folder
	command.Env = append(slices.DeleteFunc(command.Environ(), isGitVariable),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.invalid",
		"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.invalid")
	out, err := command.CombinedOutput()

	return strings.TrimSpace(string(out)), err
}

func plain(t *testing.T, folder string, args ...string) string {
	t.Helper()

	out, err := plainCommand(t, folder, args...)
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, out, err)
	}

	return out
}

// repository makes a repository with one commit, and gives the test a home of its
// own, so that no setting of the person who runs it counts.
func repository(t *testing.T, format string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	root := t.TempDir()
	plain(t, root, "init", "-q", "--object-format="+format)
	plain(t, root, "commit", "-q", "--allow-empty", "-m", "first")

	return root
}

// physical resolves links: on macOS, the temporary folder is behind one.
func physical(t *testing.T, path string) string {
	t.Helper()

	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}

	return resolved
}

// states returns the states of a repository to read the commit in. Each one
// changes a repository with one commit, and returns the folder to read.
func states() map[string]func(t *testing.T, root string) string {
	return map[string]func(t *testing.T, root string) string{
		"subfolder": func(t *testing.T, root string) string {
			t.Helper()

			err := os.Mkdir(filepath.Join(root, "sub"), 0o700)
			if err != nil {
				t.Fatal(err)
			}

			return filepath.Join(root, "sub")
		},
		"linked worktree": func(t *testing.T, root string) string {
			t.Helper()

			linked := filepath.Join(t.TempDir(), "linked")
			plain(t, root, "worktree", "add", "-q", "-b", "other", linked)
			plain(t, linked, "commit", "-q", "--allow-empty", "-m", "second")

			return linked
		},
		"detached HEAD": func(t *testing.T, root string) string {
			t.Helper()
			plain(t, root, "commit", "-q", "--allow-empty", "-m", "second")
			plain(t, root, "checkout", "-q", "HEAD~1")

			return root
		},
		"branch and tag called HEAD": func(t *testing.T, root string) string {
			t.Helper()
			plain(t, root, "update-ref", "refs/heads/HEAD", "HEAD")
			plain(t, root, "update-ref", "refs/tags/HEAD", "HEAD")
			plain(t, root, "commit", "-q", "--allow-empty", "-m", "second")

			return root
		},
		"replacement object": func(t *testing.T, root string) string {
			t.Helper()
			plain(t, root, "commit", "-q", "--allow-empty", "-m", "second")
			plain(t, root, "replace", "HEAD", "HEAD~1")

			return root
		},
	}
}

func TestCommit(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	for name, change := range states() { //nolint:paralleltest // Its subtests set HOME.
		for format, digits := range map[string]int{"sha1": 40, "sha256": 64} {
			t.Run(name+" "+format, func(t *testing.T) {
				root := repository(t, format)
				folder := change(t, root)
				head := readCheckedOut(t, root, folder)

				if head.Format != format || len(head.Commit) != digits {
					t.Errorf("%+v, want a commit in %s", head, format)
				}

				if name == "replacement object" {
					readsItself(t, folder, head.Commit)
				}
			})
		}
	}
}

// readCheckedOut reads folder, and checks the result against what a plain Git
// reads there, and against the objects of the repository at root.
func readCheckedOut(t *testing.T, root, folder string) Head {
	t.Helper()

	out := plain(t, folder, "rev-parse", "HEAD")
	want := out[strings.LastIndexByte(out, '\n')+1:] // After a warning.
	// As in a Git hook of another repository.
	t.Setenv("GIT_DIR", t.TempDir())

	head, err := ReadHead(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}

	objects := physical(t, filepath.Join(root, ".git", "objects"))
	if head.Commit != want || physical(t, head.Objects) != objects {
		t.Errorf("%+v, want commit %s in %s", head, want, objects)
	}

	return head
}

// readsItself checks that a later read sees the commit itself, whose message is
// "second", and not its replacement.
func readsItself(t *testing.T, folder, commit string) {
	t.Helper()

	found, err := find(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	text, _, err := found.run(t.Context(), folder, "cat-file", "commit", commit)
	if err != nil || !strings.HasSuffix(text, "\nsecond\n") {
		t.Errorf("cat-file: %q, %v", text, err)
	}
}

func TestCommitRefusals(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root := repository(t, "sha1")
	plain(t, root, "checkout", "-q", "--orphan", "unborn")

	_, err := ReadHead(t.Context(), root)
	if !errors.Is(err, errNoCommit) {
		t.Errorf("no commit yet: %v", err)
	}

	_, err = ReadHead(t.Context(), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Errorf("no repository: %v", err)
	}

	broken := filepath.Join(t.TempDir(), "line\nbreak")
	plain(t, root, "init", "-q", broken)
	plain(t, broken, "commit", "-q", "--allow-empty", "-m", "first")

	_, err = ReadHead(t.Context(), broken)
	if !errors.Is(err, errLineBreak) {
		t.Errorf("line break: %v", err)
	}
}

func TestOwner(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root := repository(t, "sha1")

	found, err := find(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Without the system's settings, which can trust every folder.
	found.env = []string{"GIT_CONFIG_NOSYSTEM=1"}

	_, err = found.head(t.Context(), root)
	if err != nil {
		t.Fatalf("the person's own repository: %v", err)
	}

	// Git's own test switch makes it see another owner.
	found.env = append(found.env, "GIT_TEST_ASSUME_DIFFERENT_OWNER=1")

	_, err = found.head(t.Context(), root)
	if err == nil || !strings.Contains(err.Error(), "dubious ownership") {
		t.Errorf("another owner: %v", err)
	}

	// The person's own global settings count.
	plain(
		t,
		root,
		"config",
		"--file",
		filepath.Join(os.Getenv("HOME"), ".gitconfig"),
		"safe.directory",
		"*",
	)

	_, err = found.head(t.Context(), root)
	if err != nil {
		t.Errorf("a folder that the person trusts: %v", err)
	}
}

// hostile is a repository whose settings name programs. Each of them writes the
// name of its setting into the file ran.
type hostile struct {
	root, ran, without string            // without is the local settings file before any of them.
	settings           map[string]string // The value of each setting that names a program.
}

func newHostile(t *testing.T) hostile {
	t.Helper()

	root := repository(t, "sha1")
	folder := t.TempDir()
	mark, ran := filepath.Join(folder, "mark"), filepath.Join(folder, "ran")
	script(t, mark, "echo \"$1\" >>'"+ran+"'")
	script(t, filepath.Join(folder, "hooks", "post-index-change"), "'"+mark+"' core.hooksPath")

	settings := map[string]string{"core.hooksPath": filepath.Join(folder, "hooks")}
	for _, key := range []string{
		"core.fsmonitor", "core.sshCommand", "core.pager", "pager.rev-parse", "hook.x.command",
		"diff.external", "credential.helper", "filter.x.clean", "filter.x.smudge", "filter.x.process",
	} {
		settings[key] = "'" + mark + "' " + key
	}

	err := errors.Join(
		os.WriteFile(filepath.Join(root, "file"), []byte("content\n"), 0o600),
		os.WriteFile(filepath.Join(root, ".gitattributes"), []byte("file filter=x\n"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	plain(t, root, "add", ".")
	plain(t, root, "commit", "-q", "-m", "files")
	plain(t, root, "config", "hook.x.event", "post-index-change")
	plain(t, root, "config", "protocol.ext.allow", "always")
	plain(t, root, "config", "remote.origin.url", "ext::"+mark+" protocol")

	without := read(t, filepath.Join(root, ".git", "config"))

	return hostile{root: root, ran: ran, without: without, settings: settings}
}

// set puts the named settings, and no others of the list, into the repository.
func (h hostile) set(t *testing.T, keys []string) {
	t.Helper()

	err := os.WriteFile(filepath.Join(h.root, ".git", "config"), []byte(h.without), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, key := range keys {
		plain(t, h.root, "config", key, h.settings[key])
	}
}

func TestNothingRuns(t *testing.T) { //nolint:paralleltest // newHostile sets HOME.
	repo := newHostile(t)

	found, err := find(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	keys := slices.Sorted(maps.Keys(repo.settings))

	rapid.Check(t, func(run *rapid.T) {
		drawn := rapid.SliceOfNDistinct(rapid.SampledFrom(keys), 1, len(keys), rapid.ID).
			Draw(run, "keys")
		repo.set(t, drawn)

		head, err := ReadHead(t.Context(), repo.root)
		// The remote's address starts a program, unless no protocol is allowed.
		_, _, remote := found.run(t.Context(), repo.root, "ls-remote", "origin")

		if err != nil || head.Commit == "" || remote == nil || read(t, repo.ran) != "" {
			run.Fatalf("read: %v; remote: %v; ran: %q", err, remote, read(t, repo.ran))
		}
	})

	repo.startsForPlainGit(t)
}

// startsForPlainGit shows that the same settings do start the program for a plain
// Git, so that TestNothingRuns can fail. It sets one at a time, because one
// program can stop Git before the next.
func (h hostile) startsForPlainGit(t *testing.T) {
	t.Helper()

	later := time.Now()

	for _, key := range []string{"core.fsmonitor", "core.hooksPath", "filter.x.clean", "filter.x.process"} {
		h.set(t, []string{key})

		// A newer time makes status read a file again: one through the filter, and
		// one without it, so that status writes the index and runs the hook.
		later = later.Add(time.Hour)

		err := errors.Join(
			os.Chtimes(filepath.Join(h.root, "file"), later, later),
			os.Chtimes(filepath.Join(h.root, ".gitattributes"), later, later),
		)
		if err != nil {
			t.Fatal(err)
		}

		// Git can fail here, because the program says nothing.
		_, _ = plainCommand(t, h.root, "status")

		if !strings.Contains(read(t, h.ran), key+"\n") {
			t.Errorf("a plain git status didn't start the program of %s: %q", key, read(t, h.ran))
		}
	}

	_, _ = plainCommand(t, h.root, "ls-remote", "origin")

	if !strings.Contains(read(t, h.ran), "protocol\n") {
		t.Errorf("a plain git ls-remote didn't start the remote's program: %q", read(t, h.ran))
	}
}
