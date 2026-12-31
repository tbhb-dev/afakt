// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command program plays each program of a release beside afaktup in afaktup-next's
// end-to-end test. Its file name says which one. It records its start, writes its
// version, and starts nothing.
//
// A file in the test's folder, named after the version and the program, makes it
// play a bad release.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

var errAlone = errors.New("only afaktup's end-to-end test starts this program")

func main() {
	err := play(os.Getenv("STANDIN_FOLDER"))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "program:", err)

		os.Exit(1)
	}
}

func play(folder string) error {
	if folder == "" {
		return errAlone
	}

	own, err := os.Executable()
	if err == nil {
		own, err = files.Resolve(own)
	}

	if err != nil {
		return fmt.Errorf("find this program: %w", err)
	}

	name := strings.TrimSuffix(filepath.Base(own), ".exe")

	err = count(folder, name)
	if err != nil {
		return err
	}

	content, err := os.ReadFile(filepath.Join(filepath.Dir(own), "version"))
	if err != nil {
		return errors.Join(errAlone, err)
	}

	version, _, _ := strings.Cut(string(content), " ")

	err = misbehave(filepath.Join(folder, version+"."+name))
	if err != nil {
		return err
	}

	_, err = fmt.Println(version)

	return errors.Join(err)
}

// count records this start in folder.
func count(folder, name string) error {
	mark, err := os.CreateTemp(filepath.Join(folder, "starts"), name+".")
	if err == nil {
		err = mark.Close()
	}

	if err != nil {
		return fmt.Errorf("count this start: %w", err)
	}

	return nil
}

// misbehave plays the fault that the file at path names, if there's one.
func misbehave(path string) error {
	fault, err := os.ReadFile(path) //nolint:gosec // In the test's own folder.
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read the fault: %w", err)
	}

	// Only a stand-in that tries this program may end, and never another parent.
	ppid := os.Getppid()
	if string(fault) == "kill" && ppid > 1 && os.Getenv("STANDIN_PID") == strconv.Itoa(ppid) {
		killParent(ppid)
	}

	os.Exit(1)

	return nil
}

// killParent ends the parent, which has this number, and returns once it's gone.
// An answer before that could still send it on to its next step.
func killParent(number int) {
	const poll = 10 * time.Millisecond

	parent, err := os.FindProcess(number)
	if err == nil {
		err = parent.Kill()
	}

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "program:", err)

		return
	}

	// Windows waits for any process. Linux and macOS wait only for a child, and
	// give an orphan another parent.
	_, err = parent.Wait()
	for err != nil && os.Getppid() == number {
		time.Sleep(poll)
	}
}
