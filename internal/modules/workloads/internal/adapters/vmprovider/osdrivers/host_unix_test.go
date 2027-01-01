// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package osdrivers_test

import (
	"io"
	"os"
	"os/exec"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
)

func TestCheckWorkloads(t *testing.T) {
	t.Parallel()

	err := osdrivers.CheckWorkloads()
	if err != nil {
		t.Fatalf("CheckWorkloads() = %v; want nil", err)
	}
}

const lifeReader = "AFAKT_TEST_LIFE_READER"

// actAsHost stands in for a supervisor with the variable set: it copies what it
// reads from the worker's pipe, or starts a child that tries to read it. It
// returns the exit code, and whether it did.
func actAsHost() (int, bool) {
	mode := os.Getenv(lifeReader)
	if mode == "" {
		return 0, false
	}

	life := osdrivers.Life()
	defer func() { _ = life.Close() }()

	if mode == "spawn" {
		self, err := os.Executable()
		if err != nil {
			return 1, true
		}

		child := new(exec.Cmd)
		child.Path, child.Args = self, []string{self}

		child.Env = append(os.Environ(), lifeReader+"=1")

		err = child.Start()
		if err != nil {
			return 1, true
		}

		_ = child.Wait()
	}

	_, err := io.Copy(os.Stdout, life)
	if err != nil {
		return 1, true
	}

	return 0, true
}

func checkLifeHost(t *testing.T, mode string) {
	t.Helper()

	life, lifeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = life.Close()
		_ = lifeEnd.Close()
	})

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	lock, err := os.Open(os.DevNull) // Where the owner lock is.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = lock.Close() })

	command := new(exec.Cmd)
	command.Path, command.Args = self, []string{self}

	command.Env = append(os.Environ(), lifeReader+"="+mode)
	command.ExtraFiles = []*os.File{lock}

	osdrivers.ShareLife(command, life)

	_, err = lifeEnd.WriteString("from the worker\n")
	if err == nil {
		err = lifeEnd.Close() // As a worker that's gone.
	}

	if err != nil {
		t.Fatal(err)
	}

	got, err := command.Output()
	if err != nil || string(got) != "from the worker\n" {
		t.Fatalf("read %q and %v", got, err)
	}
}

// A supervisor reads the worker's pipe at the descriptor after the owner lock.
func TestShareLife(t *testing.T) {
	t.Parallel()

	checkLifeHost(t, "1")

	err := osdrivers.StartError(nil)
	if err != nil {
		t.Fatal("no error became one:", err)
	}
}

// Never: a program that a supervisor starts reads from the worker's pipe.
func TestChildCannotReadLife(t *testing.T) {
	t.Parallel()

	checkLifeHost(t, "spawn")
}

func TestVMImageName(t *testing.T) {
	t.Parallel()

	for arch, want := range map[string]string{"amd64": "amd64", "arm64": "arm64"} {
		if got := osdrivers.VMImageName(arch); got != want {
			t.Errorf("VMImageName(%q) = %q; want %q", arch, got, want)
		}
	}
}
