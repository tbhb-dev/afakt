// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/vendortool"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	testkit "go.tbhb.dev/afakt/internal/platform/testutil"
)

const (
	modeEnv     = "AFAKT_VENDORTOOL_TEST_MODE"
	sleepMode   = "sleep"
	recordMode  = 0o600
	standIn     = "standin.exe" // Windows runs only a file with such an ending.
	waitLimit   = 5 * time.Second
	pollPause   = 10 * time.Millisecond
	processFile = "process"
	childName   = "child" // A mode of a tool, and the file with its child's ID.
	waitMode    = "wait"
)

func TestMain(m *testing.M) {
	// A copy of this test under this name stands for a vendor's program.
	if filepath.Base(os.Args[0]) == standIn {
		playTool()
	}

	if os.Getenv(modeEnv) == sleepMode {
		time.Sleep(time.Hour)
	}

	os.Exit(m.Run())
}

// playTool answers like a tool that starts a child, and ends the process.
func playTool() {
	if os.Args[1] == "--version" {
		fmt.Println("1.2.3 (fixture)")
		os.Exit(0)
	}

	child := sleeperCommand(context.Background())
	// So that it sleeps, and doesn't play the tool.
	child.Args[0] = sleepMode
	// With what Windows needs, too.
	child.Env = append(os.Environ(), child.Env...)

	if child.Start() != nil {
		os.Exit(1)
	}

	pid := []byte(strconv.Itoa(child.Process.Pid))
	// The tool runs in work, a folder of its home.
	home, err := os.OpenRoot("..")
	if err != nil || home.WriteFile(childName, pid, recordMode) != nil {
		os.Exit(1)
	}

	fmt.Println("ok")

	if os.Args[1] == waitMode {
		time.Sleep(time.Hour)
	}

	os.Exit(0)
}

// A tool that's a program of its own runs on every system, and ends with what it started.
func TestOutputEndsStartedOnEverySystem(t *testing.T) {
	t.Parallel()

	self, err := os.Executable()
	must(t, err)

	body, err := fs.ReadFile(os.DirFS(filepath.Dir(self)), filepath.Base(self))
	must(t, err)

	spec := vendor(t)
	spec.Name = standIn
	testkit.WriteProgram(t, filepath.Join(spec.Folders[0], standIn), body)

	tool, err := spec.Find(t.Context(), t.TempDir())
	must(t, err)

	for _, mode := range []string{childName, waitMode} {
		home := t.TempDir()

		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		done := make(chan error, 1)

		go func() {
			_, _, err := tool.Output(ctx, home, nil, mode)
			done <- err
		}()

		pid := childPID(ctx, t, home)

		if mode == waitMode {
			cancel()
			requireCode(t, <-done, secrets.Cancelled)
		} else {
			must(t, <-done)
		}

		waitGone(t, pid)
	}
}

// sleeperCommand returns this test's own program, as a child that sleeps.
func sleeperCommand(ctx context.Context) *exec.Cmd {
	//nolint:gosec // Test child re-execs itself.
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = []string{modeEnv + "=" + sleepMode}

	return cmd
}

func startSleeper(t *testing.T) *exec.Cmd {
	t.Helper()

	cmd := sleeperCommand(t.Context())
	process.Detach(cmd)
	process.Group(cmd)

	err := process.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = process.KillGroup(t.Context(), cmd.Process.Pid)
		_ = cmd.Wait()
	})

	return cmd
}

func makeHome(t *testing.T, homes vendortool.Homes, record string) string {
	t.Helper()

	home, err := homes.Make()
	if err != nil {
		t.Fatal(err)
	}

	if record != "" {
		err = os.WriteFile(filepath.Join(home, processFile), []byte(record), recordMode)
		if err != nil {
			t.Fatal(err)
		}
	}

	return home
}

func waitGone(t *testing.T, pid int) {
	t.Helper()

	for end := time.Now().Add(waitLimit); ; time.Sleep(pollPause) {
		_, err := process.Identity(t.Context(), pid)
		if errors.Is(err, process.ErrGone) {
			return
		}

		if time.Now().After(end) {
			t.Fatalf("process %d still running", pid)
		}
	}
}

func TestHomesMakeAndRemove(t *testing.T) {
	t.Parallel()

	homes := vendortool.Homes{Root: filepath.Join(t.TempDir(), "homes")}
	home := makeHome(t, homes, "")

	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("new home entries=%d err=%v; want empty", len(entries), err)
	}

	// The mode that this computer gives a private folder. Windows has no such modes.
	reference := filepath.Join(t.TempDir(), "private")
	must(t, os.Mkdir(reference, fixtureMode))

	private, err := os.Stat(reference)
	if err != nil {
		t.Fatal(err)
	}

	// A vendor's tool can leave a sign-in there.
	for _, folder := range []string{homes.Root, home} {
		info, err := os.Stat(folder)
		if err != nil || private == nil || info.Mode() != private.Mode() {
			t.Errorf("%s isn't private: %v, %v", folder, info, err)
		}
	}

	err = homes.Remove(home)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}

	_, err = os.Stat(home)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("home still exists: %v", err)
	}
}

func TestHomesSweep(t *testing.T) {
	t.Parallel()

	missing := vendortool.Homes{Root: filepath.Join(t.TempDir(), "absent")}

	err := missing.Sweep(t.Context())
	if err != nil {
		t.Fatalf("Sweep missing root: %v", err)
	}

	homes := vendortool.Homes{Root: t.TempDir()}
	killed := startSleeper(t)

	killedID, err := process.Identity(t.Context(), killed.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}

	spared := startSleeper(t)
	created := []string{
		makeHome(t, homes, killedID),
		makeHome(t, homes, strconv.Itoa(spared.Process.Pid)+" wrong"),
		makeHome(t, homes, ""),
		makeHome(t, homes, "12345"),
		makeHome(t, homes, "1 bad"),
	}

	err = homes.Sweep(t.Context())
	if err != nil {
		t.Fatalf("Sweep: %v", err)
	}

	waitGone(t, killed.Process.Pid)

	_, err = process.Identity(t.Context(), spared.Process.Pid)
	if err != nil {
		t.Errorf("spared process ended: %v", err)
	}

	for _, home := range created {
		_, err = os.Stat(home)
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("home %s still exists", home)
		}
	}
}
