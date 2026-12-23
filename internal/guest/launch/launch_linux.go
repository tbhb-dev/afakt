// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Exit codes of a launcher that didn't become the command.
const (
	exitFailed    = 125 // The launcher itself failed.
	exitCannotRun = 126 // The program exists, but can't run.
	exitNotFound  = 127 // The program or the working folder doesn't exist.
)

// The errors.Is calls below compare errno values.
var _ error = unix.Errno(0)

var (
	errRequest  = errors.New("invalid request")
	errNotFound = errors.New("program not found")
)

// Request is what the launcher gets as its only argument, in JSON.
type Request struct {
	// Dir is the working folder of the command.
	Dir string `json:"dir"`
	// Command is the program and its arguments. A program without a slash is
	// looked up in PATH.
	Command []string `json:"command"`
}

// Run applies the request in args and replaces the process with its command,
// which keeps the process ID and the environment. It returns only on failure,
// with the exit code for the launcher.
func Run(args []string) (int, error) {
	request, err := parse(args)
	if err != nil {
		return exitFailed, err
	}

	// Input, output, and error output are the only files that the command gets.
	err = unix.CloseRange(3, math.MaxUint32, unix.CLOSE_RANGE_CLOEXEC)
	if err != nil {
		return exitFailed, fmt.Errorf("mark open files: %w", err)
	}

	err = os.Chdir(request.Dir)
	if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) {
		return exitNotFound, fmt.Errorf("working folder: %w", err)
	}

	if err != nil {
		return exitFailed, fmt.Errorf("working folder: %w", err)
	}

	return execute(request.Command)
}

func parse(args []string) (Request, error) {
	var request Request
	if len(args) != 1 {
		return request, fmt.Errorf("%w: want 1 argument, got %d", errRequest, len(args))
	}

	// An unknown member could be a limit, so it must not be ignored.
	err := json.Unmarshal([]byte(args[0]), &request, json.RejectUnknownMembers(true))
	if err != nil {
		return request, fmt.Errorf("%w: %w", errRequest, err)
	}

	if request.Dir == "" || len(request.Command) == 0 || request.Command[0] == "" {
		return request, fmt.Errorf("%w: dir and command are required", errRequest)
	}

	return request, nil
}

// execute runs the first program that the command names, as a shell finds it.
// It tries execve itself, so nothing checks a file before the kernel does.
func execute(command []string) (int, error) {
	name := command[0]
	named := strings.ContainsRune(name, '/')

	paths := []string{name}
	if !named {
		paths = paths[:0]
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			// An empty entry is the working folder.
			if dir == "" {
				dir = "."
			}

			// Not filepath.Join, which resolves ".." without following links.
			paths = append(paths, dir+"/"+name)
		}
	}

	var denied error

	for _, path := range paths {
		// The command is the caller's choice, and runs with the caller's rights.
		err := unix.Exec(path, command, os.Environ()) //nolint:gosec

		// execve reports a missing interpreter like a missing program, and an
		// unreadable folder like a file that may not run. Stat tells them apart.
		_, statErr := os.Stat(path)
		if statErr != nil {
			if named && !errors.Is(statErr, unix.ENOENT) && !errors.Is(statErr, unix.ENOTDIR) {
				return exitCannotRun, fmt.Errorf("run %s: %w", path, err)
			}

			continue
		}

		failed := fmt.Errorf("run %s: %w", path, err)
		if errors.Is(err, unix.ENOENT) {
			failed = fmt.Errorf("run %s: its interpreter or loader: %w", path, err)
		}

		if !errors.Is(err, unix.EACCES) {
			return exitCannotRun, failed
		}

		// A later folder in PATH may have a program that can run.
		denied = failed
	}

	if denied != nil {
		return exitCannotRun, denied
	}

	return exitNotFound, fmt.Errorf("%w: %s", errNotFound, name)
}
