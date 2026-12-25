// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package gitbundle copies repository trees and verifies patches in temporary
// repositories. It uses the person's own Git and starts no program named by
// the repository or patch.
package gitbundle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/support/files"
)

const (
	// Git 2.45.0 is the first release that documents GIT_NO_LAZY_FETCH.
	minMajor, minMinor = 2, 45

	// The most that run keeps of Git's answer, and of its error text.
	outputBytes = 64 << 10
	errorBytes  = 256

	pipeDelay = time.Second // For output that a child of Git keeps open.
)

var (
	errVersion = errors.New(
		"afakt needs Git 2.45.0 or newer: update Apple's Command Line Tools, or install a newer Git",
	)
	errAnswer = errors.New("can't use this answer from Git")
)

// git is the one Git that a call uses.
type git struct {
	path string   // Absolute.
	dir  string   // When set, passed as --git-dir.
	env  []string // Variables on top of the ones that run sets.
}

// with returns a copy of g with extra variables appended to its environment.
func (g git) with(extra ...string) git {
	g.env = append(slices.Clone(g.env), extra...)

	return g
}

// bare sets up a bare repository inside temp with read access to head's
// objects. It leaves configuration, hooks, and refs behind.
func (g git) bare(ctx context.Context, temp string, head Head) (git, error) {
	iso := g.with("GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	iso.dir = filepath.Join(temp, "copy.git")

	_, _, err := iso.run(
		ctx,
		temp,
		"init",
		"-q",
		"--bare",
		"--template=",
		"--object-format="+head.Format,
	)
	if err != nil {
		return git{}, err
	}

	err = os.WriteFile(filepath.Join(iso.dir, "objects", "info", "alternates"),
		[]byte(head.Objects+"\n"), 0o600) //nolint:mnd // Owner only.
	if err != nil {
		return git{}, fmt.Errorf("write alternates: %w", err)
	}

	return iso, nil
}

// find looks for Git on PATH and checks its version, away from any repository.
func find(ctx context.Context) (git, error) {
	path, err := exec.LookPath("git")
	// LookPath gives no error for a relative path with GODEBUG=execerrdot=0.
	if err == nil && !filepath.IsAbs(path) {
		err = fmt.Errorf("%q: %w", path, exec.ErrDot)
	}

	if err != nil {
		return git{}, fmt.Errorf("find git: %w", err)
	}

	found := git{path: path, dir: "", env: nil}

	out, _, err := found.run(ctx, "/", "version")
	if err == nil {
		err = checkVersion(out)
	}

	if err != nil {
		return git{}, fmt.Errorf("%s: %w", path, err)
	}

	return found, nil
}

// checkVersion reads what "git version" printed, such as "git version 2.50.1
// (Apple Git-155)".
func checkVersion(out string) error {
	var major, minor int

	_, err := fmt.Sscanf(out, "git version %d.%d", &major, &minor)
	if err != nil || major < minMajor || major == minMajor && minor < minMinor {
		return fmt.Errorf("found %+.256q: %w", strings.TrimSpace(out), errVersion)
	}

	return nil
}

// run runs a Git command in folder. It returns Git's standard output, and the
// start of its error text if Git fails. The error has that text too.
func (g git) run(ctx context.Context, folder, name string, args ...string) (string, string, error) {
	var stdout bytes.Buffer

	// The repository has a say in what Git prints. The one byte more shows that
	// an answer is too long.
	text, err := g.runTo(ctx, nil, files.Limit(&stdout, outputBytes+1), folder, name, args...)
	if err != nil {
		return "", text, err
	}

	if stdout.Len() > outputBytes {
		return "", "", fmt.Errorf("git %s: over %d bytes: %w", name, outputBytes, errAnswer)
	}

	return stdout.String(), "", nil
}

// runTo runs a Git command in folder with input from stdin and output to stdout.
// If Git fails, it returns the start of its error text, which is in err too.
func (g git) runTo(
	ctx context.Context, stdin io.Reader, stdout io.Writer, folder, name string, args ...string,
) (string, error) {
	all := append([]string{name}, args...)
	if g.dir != "" {
		all = append([]string{"--git-dir", g.dir}, all...)
	}

	//nolint:gosec // The person's Git, with a fixed command and separate arguments.
	command := exec.CommandContext(ctx, g.path, all...)
	command.Dir = folder
	// In a Git hook, the caller's GIT_ variables point to another repository.
	command.Env = append(slices.DeleteFunc(command.Environ(), isGitVariable),
		// No protocol at all. protocol.allow=never would lose against a
		// repository's own protocol.NAME.allow.
		"GIT_ALLOW_PROTOCOL=",
		"GIT_NO_LAZY_FETCH=1",
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
	)
	command.Env = append(command.Env, g.env...)
	command.WaitDelay = pipeDelay

	var stderr bytes.Buffer

	command.Stdin = stdin
	command.Stdout = stdout
	command.Stderr = files.Limit(&stderr, errorBytes)
	err := command.Run()

	if ctx.Err() != nil {
		return "", fmt.Errorf("git %s: %w", name, ctx.Err())
	}

	if err != nil {
		text := stderr.String()

		return text, fmt.Errorf("git %s: %+q: %w", name, text, err)
	}

	return "", nil
}

// isGitVariable says whether an entry of an environment is for Git. Windows
// ignores the case of a variable's name.
func isGitVariable(entry string) bool { return strings.HasPrefix(strings.ToUpper(entry), "GIT_") }
