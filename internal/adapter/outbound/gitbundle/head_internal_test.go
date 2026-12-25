// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

const second = "commit -q --allow-empty -m second"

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

	head, read := ReadHead(t.Context(), folder)
	objects, resolved := filepath.EvalSymlinks(filepath.Join(root, ".git", "objects"))

	err := errors.Join(made, read, resolved)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasSuffix(want, head.Commit) || head.Format != format || head.Objects != objects {
		t.Errorf("%+v, want commit %s in %s", head, want, objects)
	}
}

func TestCommitRefusals(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root := repository(t, "sha1")
	broken := filepath.Join(t.TempDir(), "line\nbreak")
	do(t, root, "init", "-q", broken)
	do(t, broken, "commit", "-q", "--allow-empty", "-m", "first")
	do(t, root, "checkout", "-q", "--orphan", "unborn")

	for folder, want := range map[string]string{
		root:        errNoCommit.Error(),
		t.TempDir(): "not a git repository",
		broken:      errAnswer.Error(),
	} {
		head, err := ReadHead(t.Context(), folder)
		if head.Commit != "" || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %+v, %v", want, head, err)
		}
	}
}

// hostile makes a repository whose settings can name a program, which writes the
// setting's name into ran. set puts the named settings there.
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

// ReadHead starts no program that the repository's settings name, also when there
// is no commit to read.
func TestNothingRuns(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root, ran, set := hostile(t)
	head := filepath.Join(root, ".git", "HEAD")
	born := read(head)
	keys := strings.Fields(
		"core.fsmonitor core.hooksPath filter.x.clean core.sshCommand core.pager " +
			"pager.rev-parse hook.x.command diff.external credential.helper " +
			"filter.x.smudge filter.x.process",
	)

	rapid.Check(t, func(run *rapid.T) {
		set(rapid.SliceOfNDistinct(rapid.SampledFrom(keys), 1, len(keys), rapid.ID).
			Draw(run, "keys"))

		unborn := rapid.Bool().Draw(run, "unborn")
		if unborn {
			write(run, head, "ref: refs/heads/unborn\n")
		} else {
			write(run, head, born)
		}

		checkNothingRuns(run, root, ran, unborn)
	})

	// The same settings do start programs for a plain Git, so the check above can
	// fail. The process filter, the last key, would stop status too early.
	write(t, head, born)
	set(keys[:len(keys)-1])

	// A newer time makes status filter the one file, and write the index for the
	// other, which runs the hook.
	later := time.Now().Add(time.Hour)

	err := errors.Join(
		os.Chtimes(filepath.Join(root, "file"), later, later),
		os.Chtimes(filepath.Join(root, ".gitattributes"), later, later),
	)
	if err != nil {
		t.Fatal(err)
	}

	// The command can fail, because the program says nothing.
	_, _ = plain(t, root, "status")

	for _, key := range keys[:3] {
		if !strings.Contains(read(ran), key+"\n") {
			t.Errorf("a plain git status didn't start the program of %s: %q", key, read(ran))
		}
	}
}

func checkNothingRuns(run *rapid.T, root, ran string, unborn bool) {
	_, headErr := ReadHead(run.Context(), root)
	bundle, bundleErr := New(run.Context(), root)

	if bundle != nil {
		_ = bundle.Close()
	}

	for _, err := range []error{headErr, bundleErr} {
		if errors.Is(err, errNoCommit) != unborn || !unborn && err != nil || read(ran) != "" {
			run.Fatalf("error: %v; ran: %q", err, read(ran))
		}
	}
}
