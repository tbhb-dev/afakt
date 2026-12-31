// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The stand-in for agy is this test's own program under that name, so that the same
// cases run on every system. It reads from its user's folder what to leave behind, and
// records there what it got.
package agylogin_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	standIn     = "agy"
	hangs       = 30 * time.Second
	signInDir   = ".gemini/antigravity-cli"
	signInFile  = signInDir + "/antigravity-oauth-token"
	unifiedFile = signInFile + "-unified"
	recordMode  = 0o600
)

func TestMain(m *testing.M) {
	name := filepath.Base(os.Args[0])
	if strings.TrimSuffix(name, filepath.Ext(name)) == standIn {
		os.Exit(playAgy())
	}

	os.Exit(m.Run())
}

// unixPaths reports whether this computer's absolute paths start with a slash, as on macOS
// and Linux. On Windows, they start with a drive.
func unixPaths() bool { return filepath.IsAbs("/bin/sh") }

// playAgy acts as agy would, and returns its exit status. Like agy, it takes its user's
// folder from the name that this system has for it.
func playAgy() int {
	folder, err := os.UserHomeDir()
	if err != nil {
		return 2
	}

	home, err := os.OpenRoot(folder)
	if err != nil {
		return 2
	}

	if os.Args[1] == "--version" {
		return sayVersion(home)
	}

	if record(home) != nil || changeSignIn(home) != nil {
		return 1
	}

	if has(home, "sleep") {
		time.Sleep(hangs)
	}

	status, err := home.ReadFile("status")
	if err != nil {
		return 0
	}

	code, err := strconv.Atoi(string(status))
	if err != nil {
		return 2
	}

	return code
}

func sayVersion(home *os.Root) int {
	version, err := home.ReadFile("version")
	if err != nil {
		version = []byte("1.6.4")
	}

	fmt.Println(string(version))

	return 0
}

// record writes what this run got into home.
func record(home *os.Root) error {
	var modes strings.Builder

	for _, name := range []string{".gemini", signInDir, signInFile, unifiedFile} {
		info, err := home.Stat(name)
		if err == nil {
			modes.WriteString(info.Mode().String() + "\n")
		}
	}

	input, err := home.ReadFile(signInFile)
	if err != nil {
		return err
	}

	unified, err := home.ReadFile(unifiedFile)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}

	// Like a tool that prints its sign-in.
	show(input)

	return errors.Join(
		err,
		home.WriteFile("args", []byte(strings.Join(os.Args[1:], "\n")+"\n"), recordMode),
		home.WriteFile("env", []byte(strings.Join(os.Environ(), "\n")+"\n"), recordMode),
		home.WriteFile("modes", []byte(modes.String()), recordMode),
		home.WriteFile("seen", input, recordMode),
		home.WriteFile("seen-unified", unified, recordMode),
	)
}

func show(signIn []byte) {
	_, _ = os.Stdout.Write(signIn)
	_, _ = os.Stderr.Write(signIn)
}

func has(home *os.Root, name string) bool {
	_, err := home.Stat(name)

	return err == nil
}

// changeSignIn does to the sign-in what the files in home ask for.
func changeSignIn(home *os.Root) error {
	var errs []error

	after, err := home.ReadFile("after")
	if err == nil {
		target := unifiedFile
		if has(home, "write-input") {
			target = signInFile
		}

		errs = append(errs, home.WriteFile(target, after, recordMode))
		show(after)
	}

	if has(home, "remove") {
		for _, name := range []string{signInFile, unifiedFile} {
			err = home.Remove(name)
			if !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}
