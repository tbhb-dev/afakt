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

	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/driver/process"
	"go.tbhb.dev/afakt/internal/driver/process/host"
)

const (
	modeEnv     = "AFAKT_VENDORTOOL_TEST_MODE"
	sleepMode   = "sleep"
	recordMode  = 0o600
	waitLimit   = 5 * time.Second
	pollPause   = 10 * time.Millisecond
	processFile = "process"
)

func TestMain(m *testing.M) {
	if os.Getenv(modeEnv) == sleepMode {
		time.Sleep(time.Hour)
	}

	os.Exit(m.Run())
}

func startSleeper(t *testing.T) *exec.Cmd {
	t.Helper()

	//nolint:gosec // Test child re-execs itself.
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = []string{modeEnv + "=" + sleepMode}
	host.Detach(cmd)
	host.Group(cmd)

	err := cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = host.KillGroup(t.Context(), cmd.Process.Pid)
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
		_, err := host.Identity(t.Context(), pid)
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

	killedID, err := host.Identity(t.Context(), killed.Process.Pid)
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

	_, err = host.Identity(t.Context(), spared.Process.Pid)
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
