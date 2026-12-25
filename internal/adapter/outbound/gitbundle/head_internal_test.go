// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

const second = "commit -q --allow-empty -m second"

// plain runs Git as a person would, but with no settings and no GIT_ variable of
// the computer that the test runs on.
func plain(t *testing.T, folder string, args ...string) (string, error) {
	t.Helper()

	command := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // The test's own.
	command.Dir = folder
	command.Env = append(slices.DeleteFunc(command.Environ(), isGitVariable),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_AUTHOR_NAME=a",
		"GIT_AUTHOR_EMAIL=a@b.invalid", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@b.invalid")
	out, err := command.CombinedOutput()

	return strings.TrimSpace(string(out)), err
}

// do is plain for a command that has to work.
func do(t *testing.T, folder string, args ...string) string {
	t.Helper()

	out, err := plain(t, folder, args...)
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
	do(t, root, "init", "-q", "--object-format="+format)
	do(t, root, "commit", "-q", "--allow-empty", "-m", "first")

	return root
}

func TestCommit(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	for name, commands := range map[string][]string{ //nolint:paralleltest // The subtests set HOME.
		"subfolder": nil,
		"linked":    {"worktree add -q -b other linked", "-C linked " + second},
		"detached":  {second, "checkout -q HEAD~1"},
		"both-HEAD": {"update-ref refs/heads/HEAD HEAD", "update-ref refs/tags/HEAD HEAD", second},
		"replaced":  {second, "replace HEAD HEAD~1"},
	} {
		for _, format := range []string{"sha1", "sha256"} {
			t.Run(name+" "+format, func(t *testing.T) { checkCommit(t, format, name, commands) })
		}
	}
}

// checkCommit reads the folder called name in a repository after the commands.
func checkCommit(t *testing.T, format, name string, commands []string) {
	t.Helper()

	root := repository(t, format)
	for _, command := range commands {
		do(t, root, strings.Fields(command)...)
	}

	folder := filepath.Join(root, name)
	made := os.MkdirAll(folder, 0o700)
	want := do(t, folder, "rev-parse", "HEAD") // A warning can come before it.
	t.Setenv("GIT_DIR", t.TempDir())           // As in a Git hook of another repository.

	head, read := ReadHead(t.Context(), folder)
	found, ready := find(t.Context())
	objects, resolved := filepath.EvalSymlinks(filepath.Join(root, ".git", "objects"))

	err := errors.Join(made, read, ready, resolved)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasSuffix(want, head.Commit) || head.Format != format || head.Objects != objects {
		t.Errorf("%+v, want commit %s in %s", head, want, objects)
	}

	// Later reads see the commit itself, and not its replacement.
	text, _, err := found.run(t.Context(), folder, "cat-file", "commit", head.Commit)
	if name == "replaced" && (err != nil || !strings.HasSuffix(text, "\nsecond\n")) {
		t.Errorf("cat-file: %q, %v", text, err)
	}
}

func TestCommitRefusals(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root := repository(t, "sha1")
	broken := filepath.Join(t.TempDir(), "line\nbreak")
	do(t, root, "init", "-q", broken)
	do(t, broken, "commit", "-q", "--allow-empty", "-m", "first")
	do(t, root, "checkout", "-q", "--orphan", "unborn")

	none, odd := errNoCommit.Error(), errAnswer.Error()
	for folder, want := range map[string]string{root: none, t.TempDir(): "not a git repository", broken: odd} {
		_, err := ReadHead(t.Context(), folder)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %v", want, err)
		}
	}
}

func TestOwner(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root := repository(t, "sha1")

	found, err := find(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Without the system's settings, which can trust every folder. The second
	// variable is Git's own test switch, which makes it see another owner.
	found.env = []string{"GIT_CONFIG_NOSYSTEM=1"}
	_, own := found.head(t.Context(), root)
	found.env = append(found.env, "GIT_TEST_ASSUME_DIFFERENT_OWNER=1")
	_, other := found.head(t.Context(), root)

	// The person's own global settings count.
	do(
		t,
		root,
		"config",
		"--file",
		filepath.Join(os.Getenv("HOME"), ".gitconfig"),
		"safe.directory",
		"*",
	)
	_, trusted := found.head(t.Context(), root)

	if own != nil || trusted != nil || other == nil ||
		!strings.Contains(other.Error(), "dubious ownership") {
		t.Errorf("own: %v; another owner: %v; trusted: %v", own, other, trusted)
	}
}

// hostile makes a repository whose settings can name the program mark, which
// writes the setting's name into ran. set puts the named settings there.
func hostile(t *testing.T) (string, string, func(keys []string)) {
	t.Helper()

	root := repository(t, "sha1")
	folder := t.TempDir()
	mark, ran := filepath.Join(folder, "mark"), filepath.Join(folder, "ran")
	write(t, mark, "#!/bin/sh\necho \"$1\" >>'"+ran+"'")
	write(t, filepath.Join(folder, "post-index-change"), "#!/bin/sh\n'"+mark+"' core.hooksPath")
	write(t, filepath.Join(root, "file"), "")
	write(t, filepath.Join(root, ".gitattributes"), "file filter=x\n")
	do(t, root, "add", ".")
	do(t, root, "config", "hook.x.event", "post-index-change")
	do(t, root, "config", "protocol.ext.allow", "always")
	do(t, root, "config", "remote.origin.url", "ext::"+mark+" protocol")

	config := filepath.Join(root, ".git", "config")
	without := read(config)

	return root, ran, func(keys []string) {
		write(t, config, without)

		for _, key := range keys {
			value := "'" + mark + "' " + key
			if key == "core.hooksPath" {
				value = folder
			}

			do(t, root, "config", key, value)
		}
	}
}

func TestNothingRuns(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root, ran, set := hostile(t)
	keys := strings.Fields(
		"core.fsmonitor core.hooksPath filter.x.clean core.sshCommand core.pager " +
			"pager.rev-parse hook.x.command diff.external credential.helper filter.x.smudge filter.x.process",
	)

	found, err := find(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(run *rapid.T) {
		set(
			rapid.SliceOfNDistinct(rapid.SampledFrom(keys), 1, len(keys), rapid.ID).
				Draw(run, "keys"),
		)

		_, err := ReadHead(t.Context(), root)
		// The remote's address starts a program, unless no protocol is allowed.
		_, _, remote := found.run(t.Context(), root, "ls-remote", "origin")

		if err != nil || remote == nil || read(ran) != "" {
			run.Fatalf("read: %v; remote: %v; ran: %q", err, remote, read(ran))
		}
	})

	// The same settings do start the programs for a plain Git, so the check above
	// can fail. The process filter, the last key, would stop status too early.
	set(keys[:len(keys)-1])

	// A newer time makes status write the index, which runs the hook.
	later := time.Now().Add(time.Hour)

	err = os.Chtimes(filepath.Join(root, ".gitattributes"), later, later)
	if err != nil {
		t.Fatal(err)
	}

	// Both commands can fail, because the program says nothing.
	_, _ = plain(t, root, "status")
	_, _ = plain(t, root, "ls-remote", "origin")

	for _, key := range append(keys[:3:3], "protocol") {
		if !strings.Contains(read(ran), key+"\n") {
			t.Errorf("a plain Git didn't start the program of %s: %q", key, read(ran))
		}
	}
}
