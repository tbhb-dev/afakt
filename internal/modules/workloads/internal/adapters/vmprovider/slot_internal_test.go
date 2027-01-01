// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"io"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const slotHolder = "AFAKT_TEST_SLOT_HOLDER"

// With the variable set, the test binary stands in for a supervisor: it holds
// what it inherited until its input closes.
func TestMain(m *testing.M) {
	if os.Getenv(slotHolder) != "" {
		_, _ = os.Stdout.WriteString("up")
		_, _ = io.Copy(io.Discard, os.Stdin)

		os.Exit(0)
	}

	if startedAsSupervisor() {
		os.Exit(superviseWithoutAMachine())
	}

	os.Exit(m.Run())
}

// Safety: a worker's slot names its workload, and stays held after the worker has
// let go, for as long as the supervisor runs.
func TestStartSupervisorKeepsTheSlot(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	provider.client = &Client{Worker: "worker-1", Remove: false}

	life, lifeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = life.Close(), lifeEnd.Close() })

	provider.life = life

	dir := managedFolder(t, provider, "slot")

	lock, err := lockPastReaders(dir + string(os.PathSeparator) + ownerLock)
	if err != nil || lock == nil {
		t.Fatal(err)

		return
	}

	holder, input, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = holder.Close(), input.Close() })

	stop := startHolder(t, &provider, lock, holder)

	err = lock.Close() // As a worker that's gone.
	if err != nil {
		t.Fatal(err)
	}

	held, err := provider.HeldSlots()
	if err != nil || !slices.Equal(held, []string{"wl_slot"}) {
		t.Fatalf("held %q and %v", held, err)
	}

	err = input.Close()
	if err != nil {
		t.Fatal(err)
	}

	stop()

	waitForFreeSlot(t, provider)
}

func waitForFreeSlot(t *testing.T, provider Provider) {
	t.Helper()

	// A program that another test starts has a copy of each open file until it runs,
	// so the slot may come free a moment later.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(retryDelay) {
		held, err := provider.HeldSlots()
		if err == nil && len(held) == 0 {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("after the supervisor's end: %q and %v", held, err)
		}
	}
}

// startHolder starts a stand-in supervisor that runs until input closes, and
// returns a wait for its end.
func startHolder(t *testing.T, provider *Provider, lock *files.Lock, input *os.File) func() {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 20*time.Second)
	t.Cleanup(cancel)

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	cmd := new(exec.Cmd)
	cmd.Path, cmd.Args = self, []string{self}

	cmd.Env = append(os.Environ(), slotHolder+"=1")

	cmd.Stdin = input

	output, err := cmd.StdoutPipe()
	if err != nil || output == nil {
		t.Fatal(err)
	}

	err = provider.startSupervisor(cmd, lock, "wl_slot")
	if err != nil {
		t.Fatal(err)
	}

	context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })

	_, err = io.ReadFull(output, make([]byte, 2))
	if err != nil {
		t.Fatal(err)
	}

	return func() { _ = cmd.Wait() }
}
