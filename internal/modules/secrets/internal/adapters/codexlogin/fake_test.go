// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The stand-in for Codex is this test's own program under that name, so that the same
// cases run on every system. It reads from its home what to leave behind, and records
// there what it got.
package codexlogin_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	standIn    = "codex"
	hangs      = 30 * time.Second
	authFile   = ".codex/auth.json"
	recordMode = 0o600
)

func TestMain(m *testing.M) {
	name := filepath.Base(os.Args[0])
	if strings.TrimSuffix(name, filepath.Ext(name)) == standIn {
		os.Exit(playCodex())
	}

	os.Exit(m.Run())
}

// unixPaths reports whether this computer's absolute paths start with a slash, as on macOS
// and Linux. On Windows, they start with a drive.
func unixPaths() bool { return filepath.IsAbs("/bin/sh") }

// playCodex acts as Codex would, and returns its exit status.
func playCodex() int {
	home, err := os.OpenRoot(os.Getenv("HOME"))
	if err != nil {
		return 2
	}

	if os.Args[1] == "--version" {
		return sayVersion(home)
	}

	if record(home) != nil || leave(home) != nil {
		return 1
	}

	if has(home, "sleep") {
		time.Sleep(hangs)
	}

	status, err := strconv.Atoi(read(home.Name(), "status"))
	if err != nil {
		return 0
	}

	return status
}

func sayVersion(home *os.Root) int {
	version, err := home.ReadFile("version")
	if err != nil {
		version = []byte("codex-cli 0.180.0")
	}

	fmt.Println(string(version))

	return 0
}

// record writes what this run got into home.
func record(home *os.Root) error {
	// Codex takes the folder that this names before the one in its user's folder.
	named, set := os.LookupEnv("CODEX_HOME")
	if set && named != filepath.Join(home.Name(), ".codex") {
		return fs.ErrInvalid
	}

	auth, authErr := home.ReadFile(authFile)
	config, configErr := home.ReadFile(".codex/config.toml")

	err := errors.Join(
		authErr, configErr,
		home.WriteFile("args", []byte(strings.Join(os.Args[1:], "\n")+"\n"), recordMode),
		home.WriteFile("seen-auth", auth, recordMode),
		home.WriteFile("seen-config", config, recordMode),
	)
	// Like a tool that prints its sign-in.
	show(auth)

	return err
}

func show(signIn []byte) {
	_, _ = os.Stdout.Write(signIn)
	_, _ = os.Stderr.Write(signIn)
}

func has(home *os.Root, name string) bool {
	_, err := home.Stat(name)

	return err == nil
}

// leave does to the sign-in what the files in home ask for.
func leave(home *os.Root) error {
	var errs []error

	after, afterErr := home.ReadFile("after")
	if afterErr == nil {
		errs = append(errs, home.WriteFile(authFile, after, recordMode))
		show(after)
	}

	temp, tempErr := home.ReadFile("temp")
	if tempErr == nil {
		errs = append(errs, home.WriteFile(".codex/.auth-tmp", temp, recordMode))
	}

	target := filepath.Join(home.Name(), "target")

	if has(home, "link") {
		errs = append(errs, home.Remove(authFile), home.Symlink(target, authFile))
	}

	if has(home, "temp-link") {
		errs = append(errs, home.Symlink(target, ".codex/.auth-link"))
	}

	if has(home, "remove") {
		errs = append(errs, home.Remove(authFile))
	}

	if has(home, "pipe") {
		pipe := exec.CommandContext(context.Background(), "/usr/bin/mkfifo")
		pipe.Args = append(pipe.Args, filepath.Join(home.Name(), ".codex", ".auth-pipe"))
		errs = append(errs, pipe.Run())
	}

	return errors.Join(errs...)
}
