// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package program knows the running program's place among the installed ones.
package program

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	processhost "go.tbhb.dev/afakt/internal/driver/process/host"
	"go.tbhb.dev/afakt/internal/support/capture"
)

const (
	// InUse is the lock file in the folder of an installed version. Each program of
	// the version holds a shared lock on it while it runs, and afaktup removes only
	// a version whose lock it holds alone.
	InUse = "in-use"

	// Removed starts the name that a version's folder gets in "staging", where
	// afaktup moves it before it deletes the files.
	Removed = "removed-"

	// onTrial is set for a program that Try runs.
	onTrial = "AFAKTUP_TRIAL"

	trialLimit       = time.Minute
	pipeDelay        = time.Second // For output that a process outside the group keeps open.
	trialStderrLimit = 200
)

var (
	errChanging = errors.New("afaktup is changing this version: run the command again")
	errOnTrial  = errors.New("a program on trial can't try another one")
	errMissing  = errors.New("install the release again")
)

//nolint:gochecknoglobals // They belong to the process, as its executable does.
var (
	// ownFile asks once, because Linux changes its answer when the file moves.
	ownFile = sync.OnceValues(findFile)

	// held keeps the lock. Go closes a file that nothing refers to.
	held files.Lock
)

func findFile() (string, error) {
	path, err := os.Executable()
	if err == nil {
		// macOS names the link that was called.
		path, err = filepath.EvalSymlinks(path)
	}

	if err != nil {
		return "", fmt.Errorf("find this program: %w", err)
	}

	return path, nil
}

// Find returns the path of the program with this name beside the running one,
// whatever link led to that. The name has no suffix, on Windows either. A program
// that isn't there is an error that says what to do.
func Find(name string) (string, error) {
	own, err := ownFile()
	if err != nil {
		return "", err
	}

	folder := filepath.Dir(own)

	path := filepath.Join(folder, name)
	if suffix := filepath.Ext(own); strings.EqualFold(suffix, ".exe") {
		path += suffix
	}

	_, err = os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%s is missing from %s: %w", name, folder, errMissing)
	}

	if err != nil {
		return "", fmt.Errorf("find %s: %w", name, err)
	}

	return path, nil
}

// Become replaces the running program with command, which gets its process ID and
// its standard streams. It returns only if that fails. Windows can't replace a
// program. There, it runs command beside this one, and returns its result.
func Become(command *exec.Cmd) error {
	//nolint:gosec // The caller's program.
	err := syscall.Exec(command.Path, command.Args, command.Environ())
	if errors.Is(err, errors.ErrUnsupported) {
		err = command.Run()
	}

	if err != nil {
		return fmt.Errorf("run %s: %w", command.Path, err)
	}

	return nil
}

// Hold keeps the running program's version installed until the program ends. Each
// program of a release calls it before anything else, with its stamped version. A
// program that afaktup didn't install holds nothing.
//
// It fails when afaktup is changing the version. It also fails when the program's
// folder is another version's: macOS knows only the link that was called, which
// can lead elsewhere by now.
func Hold(version string) error {
	own, err := ownFile()
	if err != nil {
		return refuse(err)
	}

	return hold(filepath.Dir(own), version)
}

func hold(folder, version string) error {
	parent, name := filepath.Base(filepath.Dir(folder)), filepath.Base(folder)

	switch {
	case parent == "staging" && strings.HasPrefix(name, Removed):
		return errChanging // Linux follows a running program that moves.
	case parent != "versions":
		return nil
	case name != version:
		return errChanging
	}

	path := filepath.Join(folder, InUse)

	lock, err := host.New().TryLock(path, files.Shared)
	if errors.Is(err, os.ErrNotExist) {
		return checkDamage(folder)
	}

	if err != nil {
		return refuse(err)
	}

	return keep(lock, path)
}

// keep holds lock until the program ends if path still leads to its file. If not,
// afaktup has moved the version away, and the lock protects nothing.
func keep(lock files.Lock, path string) error {
	err := checkSame(lock, path)
	if err != nil {
		return errors.Join(err, lock.Unlock())
	}

	held = lock

	return nil
}

// checkDamage lets a program without a lock file start only if somebody deleted
// that file, so that afaktup can repair its own version. A version that afaktup
// removes or installs meanwhile also lacks the file for a moment.
func checkDamage(folder string) error {
	open, err := os.Open(folder) //nolint:gosec // The running program's own folder.
	if err != nil {
		return refuse(err)
	}

	defer func() { _ = open.Close() }()

	return checkMissing(open, folder)
}

// checkMissing succeeds if folder has no lock file and is still the open one. No
// other folder can get its identity while it's open.
func checkMissing(open *os.File, folder string) error {
	_, err := os.Lstat(filepath.Join(folder, InUse))
	if errors.Is(err, os.ErrNotExist) {
		return checkSame(open, folder)
	}

	return refuse(cmp.Or(err, os.ErrExist))
}

func checkSame(open interface{ Stat() (os.FileInfo, error) }, path string) error {
	mine, openErr := open.Stat()
	installed, pathErr := os.Stat(path)

	err := errors.Join(openErr, pathErr)
	if err != nil {
		return refuse(err)
	}

	if !os.SameFile(mine, installed) {
		return errChanging
	}

	return nil
}

func refuse(cause error) error { return fmt.Errorf("%w (%w)", errChanging, cause) }

// Try runs the program at path for at most one minute, and returns its standard
// output, also when the program fails. The program gets only the variables in env,
// and one that keeps it from trying another program in turn.
func Try(ctx context.Context, env []string, path string, args ...string) (string, error) {
	_, nested := os.LookupEnv(onTrial)
	if nested {
		return "", errOnTrial
	}

	ctx, cancel := context.WithTimeout(ctx, trialLimit)
	defer cancel()

	var stdout, stderr strings.Builder

	command := exec.CommandContext(ctx, path, args...) //nolint:gosec // The caller's program.

	command.Env = append(slices.Clone(env), onTrial+"=1")
	command.Stdout, command.Stderr = &stdout, capture.Limit(&stderr, trialStderrLimit)
	command.WaitDelay = pipeDelay
	processhost.Group(command)

	err := command.Run()
	if err == nil {
		return stdout.String(), nil
	}

	if ctx.Err() != nil {
		err = fmt.Errorf("%w (%w)", ctx.Err(), err)
	}

	reason := strings.TrimSpace(stderr.String())
	if reason != "" {
		err = fmt.Errorf("%w: %q", err, reason)
	}

	return stdout.String(), fmt.Errorf("try %s: %w", path, err)
}
