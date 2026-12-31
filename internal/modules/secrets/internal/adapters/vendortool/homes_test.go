// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/vendortool"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

const (
	waitLimit   = 5 * time.Second
	pollPause   = 10 * time.Millisecond
	heldFor     = 200 * time.Millisecond // As an ending program holds a file.
	processFile = "process"
)

// startSleeper starts a child that sleeps, with folder as its working folder.
func startSleeper(t *testing.T, folder string) *exec.Cmd {
	t.Helper()

	cmd := childCommand(t.Context(), sleepMode)
	cmd.Dir = folder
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

// A vendor's program that's still ending can hold a file of its sign-in for a moment.
func TestHomesRemoveOpenFile(t *testing.T) {
	t.Parallel()

	homes := vendortool.Homes{Root: filepath.Join(t.TempDir(), "homes")}
	home := makeHome(t, homes, "")

	// Not through an os.Root, which lets others delete the file that it opens.
	file, err := os.Create(filepath.Clean(filepath.Join(home, "auth.json")))
	must(t, err)

	closed := make(chan error, 1)

	time.AfterFunc(heldFor, func() { closed <- file.Close() })

	err = homes.Remove(home)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}

	must(t, <-closed)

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
	// Its working folder holds its home open until it has ended.
	held := makeHome(t, homes, "")
	killed := startSleeper(t, held)

	killedID, err := process.Identity(t.Context(), killed.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}

	must(t, os.WriteFile(filepath.Join(held, processFile), []byte(killedID), recordMode))

	spared := startSleeper(t, t.TempDir())
	created := []string{
		held,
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
