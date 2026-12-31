// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The stand-in for a vendor's program is this test's own program under another name, so
// that the same cases run on every system.
package vendortool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	standIn   = "fixture"
	installed = "afakt-fixture" // No computer has it in a system's folder.
	playFile  = "play"          // Beside a stand-in: what it does when asked for its version.

	modeEnv   = "AFAKT_VENDORTOOL_TEST_MODE"
	textEnv   = "AFAKT_VENDORTOOL_TEST_TEXT"
	sleepMode = "sleep"
	lateMode  = "late"

	childName    = "child"  // A mode of a tool, and the file with its child's ID.
	reportName   = "report" // The file with what a tool was given.
	waitMode     = "wait"
	inspectMode  = "inspect"
	overflowMode = "overflow"
	recordMode   = 0o600
)

// report is what a tool was given, and where it finds its user's folders.
type report struct {
	Env       []string `json:"env"`
	Folder    string   `json:"folder"`
	NoInput   bool     `json:"noInput"`
	Home      string   `json:"home"`
	Temporary string   `json:"temporary"`
	Settings  string   `json:"settings"`
	Cache     string   `json:"cache"`
}

func TestMain(m *testing.M) {
	switch os.Getenv(modeEnv) {
	case sleepMode:
		signal.Ignore(syscall.SIGTERM, syscall.SIGHUP)
		time.Sleep(time.Hour)
	case lateMode:
		time.Sleep(time.Second)
		fmt.Println(os.Getenv(textEnv))
		os.Exit(0)
	}

	name := filepath.Base(os.Args[0])
	switch strings.TrimSuffix(name, filepath.Ext(name)) {
	case standIn, installed:
		os.Exit(play())
	}

	os.Exit(m.Run())
}

// play acts as a vendor's tool would, and returns its exit status.
func play() int {
	switch os.Args[1] {
	case "--version":
		return answerVersion()
	case inspectMode:
		return inspect()
	case overflowMode:
		_, _ = os.Stdout.Write(make([]byte, 1<<20+1))

		return 0
	}

	return startChild()
}

func answerVersion() int {
	line := "out 1.2.3 (fixture)"

	folder, err := os.OpenRoot(filepath.Dir(os.Args[0]))
	if err == nil {
		data, readErr := folder.ReadFile(playFile)
		if readErr == nil {
			line = string(data)
		}
	}

	verb, text, _ := strings.Cut(line, " ")

	switch verb {
	case "out":
		fmt.Println(text)
	case "fail":
		fmt.Fprintln(os.Stderr, text)

		return 1
	case "exit":
		status, err := strconv.Atoi(text)
		if err != nil {
			return 2
		}

		return status
	case "late":
		return leaveChild(lateMode, text)
	case "hold":
		return leaveChild(sleepMode, "")
	}

	return 0
}

// leaveChild starts a child that keeps the tool's output open.
func leaveChild(mode, text string) int {
	child := childCommand(context.Background(), mode)
	child.Env = append(child.Env, textEnv+"="+text)
	child.Stdout = os.Stdout

	if child.Start() != nil {
		return 2
	}

	return 0
}

// startChild starts a child that holds the output open, and writes its ID in the home.
func startChild() int {
	child := childCommand(context.Background(), sleepMode)
	child.Stdout = os.Stdout

	if child.Start() != nil {
		return 2
	}

	// The tool runs in work, a folder of its home.
	home, err := os.OpenRoot("..")
	if err != nil {
		return 2
	}

	pid := []byte(strconv.Itoa(child.Process.Pid))
	if home.WriteFile(childName, pid, recordMode) != nil {
		return 2
	}

	fmt.Println("ok")

	if os.Args[1] == waitMode {
		time.Sleep(time.Hour)
	}

	return 0
}

func inspect() int {
	var (
		got  report
		errs [5]error
	)

	got.Env = os.Environ()

	got.Folder, errs[0] = os.Getwd()
	read, err := os.Stdin.Read(make([]byte, 1))
	got.NoInput = read == 0 && errors.Is(err, io.EOF)
	got.Home, errs[1] = os.UserHomeDir()
	got.Temporary = os.TempDir()
	got.Settings, errs[2] = os.UserConfigDir()
	got.Cache, errs[3] = os.UserCacheDir()

	data, marshalErr := json.Marshal(got)
	errs[4] = marshalErr

	home, openErr := os.OpenRoot("..")
	if openErr != nil || errors.Join(errs[:]...) != nil ||
		home.WriteFile(reportName, data, recordMode) != nil {
		return 2
	}

	fmt.Println("ok")
	fmt.Fprintln(os.Stderr, privateMarker)

	return 7
}

// childCommand returns this program itself, as a child in mode.
func childCommand(ctx context.Context, mode string) *exec.Cmd {
	//nolint:gosec // Test child re-execs itself.
	cmd := exec.CommandContext(ctx, os.Args[0])
	// So that it doesn't play the tool.
	cmd.Args[0] = mode
	// With what Windows needs, too.
	cmd.Env = append(os.Environ(), modeEnv+"="+mode)

	return cmd
}
