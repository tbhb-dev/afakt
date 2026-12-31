// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The stand-in for Claude is this test's own program under that name, so that the same
// cases run on every system. It reads its answers from its home and records there what
// it got.
package claudecode_test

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
	standIn    = "claude"
	hangs      = 30 * time.Second
	recordMode = 0o600
)

func TestMain(m *testing.M) {
	name := filepath.Base(os.Args[0])
	if strings.TrimSuffix(name, filepath.Ext(name)) == standIn {
		os.Exit(playClaude())
	}

	os.Exit(m.Run())
}

// playClaude acts as Claude would, and returns its exit status.
func playClaude() int {
	home, err := os.OpenRoot(os.Getenv("HOME"))
	if err != nil {
		return 2
	}

	if os.Args[1] == "--version" {
		return sayVersion(home)
	}

	if record(home) != nil {
		return 1
	}

	_, err = home.Stat("sleep")
	if err == nil {
		time.Sleep(hangs)

		return 0
	}

	return answer(home)
}

func sayVersion(home *os.Root) int {
	version, err := home.ReadFile("version")
	if err != nil {
		version = []byte("2.1.346 (Claude Code)")
	}

	fmt.Println(string(version))

	_, err = home.Stat("block-work")
	if err != nil {
		return 0
	}

	// Windows keeps a program's working folder, so this one leaves it first.
	err = errors.Join(
		os.Chdir(home.Name()), home.RemoveAll("work"),
		home.WriteFile("work", []byte("1"), recordMode),
	)
	if err != nil {
		return 2
	}

	return 0
}

// record writes what this run got into home.
func record(home *os.Root) error {
	config, err := os.OpenRoot(os.Getenv("CLAUDE_CONFIG_DIR"))
	if err != nil {
		return err
	}

	settings, readErr := config.ReadFile("settings.json")
	folder, folderErr := config.Stat(".")
	file, fileErr := config.Stat("settings.json")

	err = errors.Join(readErr, folderErr, fileErr)
	if err != nil || folder == nil || file == nil {
		return errors.Join(err, fs.ErrInvalid)
	}

	return errors.Join(
		note(home, "args", strings.Join(os.Args[1:], "\n")+"\n"),
		note(home, "env", strings.Join(os.Environ(), "\n")+"\n"),
		note(home, "seen-settings", string(settings)),
		note(home, "seen-mode", modes(folder, file)),
		note(home, "ran", "1"),
	)
}

func note(home *os.Root, name, content string) error {
	return home.WriteFile(name, []byte(content), recordMode)
}

func modes(folder, file fs.FileInfo) string {
	return folder.Mode().String() + "\n" + file.Mode().String()
}

func answer(home *os.Root) int {
	out, err := home.ReadFile("out")
	if err != nil {
		return 1
	}

	_, _ = os.Stdout.Write(out)

	text, err := home.ReadFile("status")
	if err != nil {
		return 0
	}

	status, err := strconv.Atoi(string(text))
	if err != nil {
		return 2
	}

	return status
}
