// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package gitbundle reads which commit is checked out in a repository that isn't
// trusted. It uses the person's own Git, and starts no program that the
// repository names.
package gitbundle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// Git 2.45.0 is the first release that documents GIT_NO_LAZY_FETCH.
	minMajor, minMinor = 2, 45

	errorBytes = 256
	pipeDelay  = time.Second // For output that a child of Git keeps open.
)

var errVersion = errors.New(
	"afakt needs Git 2.45.0 or newer: update Apple's Command Line Tools, or install a newer Git",
)

// git is the one Git that a call uses.
type git struct {
	path string   // Absolute.
	env  []string // Variables on top of the ones that run sets. Only tests use it.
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

	found := git{path: path, env: nil}

	out, _, err := found.run(ctx, "/", "version")
	if err != nil {
		return git{}, err
	}

	err = checkVersion(out)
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
	if err != nil {
		return fmt.Errorf(
			"can't read a version from %s: %w",
			strconv.QuoteToASCII(out[:min(len(out), errorBytes)]),
			errVersion,
		)
	}

	if major < minMajor || major == minMajor && minor < minMinor {
		version := strings.TrimSpace(strings.TrimPrefix(out, "git version "))

		return fmt.Errorf("this is Git %s: %w", strconv.QuoteToASCII(version), errVersion)
	}

	return nil
}

// run runs a Git command in folder. It returns Git's standard output, and the
// start of its error text, which the error has too.
func (g git) run(ctx context.Context, folder, name string, args ...string) (string, string, error) {
	//nolint:gosec // The person's Git, with a fixed command and separate arguments.
	command := exec.CommandContext(ctx, g.path, append([]string{name}, args...)...)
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

	var stdout, stderr bytes.Buffer

	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()

	if ctx.Err() != nil {
		return "", "", fmt.Errorf("git %s: %w", name, ctx.Err())
	}

	if err == nil {
		return stdout.String(), "", nil
	}

	text := string(stderr.Next(errorBytes))
	if text == "" {
		return "", "", fmt.Errorf("git %s: %w", name, err)
	}

	return "", text, fmt.Errorf("git %s: %s: %w", name, strconv.QuoteToASCII(text), err)
}

// isGitVariable says whether an entry of an environment is for Git. Windows
// ignores the case of a variable's name.
func isGitVariable(entry string) bool { return strings.HasPrefix(strings.ToUpper(entry), "GIT_") }
