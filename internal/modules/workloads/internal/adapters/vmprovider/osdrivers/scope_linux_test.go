// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/local"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

const supervisorProgram = "/opt/afakt-workload"

// leave calls LeaveService with program in the folder dir, the only one of the
// search path, in the place of systemd-run.
func leave(t *testing.T, dir, program string) (*exec.Cmd, error) {
	t.Helper()

	err := os.Symlink(program, filepath.Join(dir, "systemd-run"))
	if err != nil {
		t.Fatal(err)
	}

	command := new(exec.Cmd)
	command.Path, command.Args = supervisorProgram, []string{supervisorProgram, "--flag"}

	return command, osdrivers.LeaveService(t.Context(), command, "afakt-instance-one")
}

// Liveness: with a user manager, the program starts in a scope of its own, which
// keeps running when the kernel ends one of its processes for its memory.
func TestLeaveService(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)

	command, err := leave(t, dir, "/bin/true")
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"systemd-run", "--user", "--scope", "--quiet", "--collect", "--property=Delegate=yes",
		"--property=OOMPolicy=continue", "--unit=afakt-instance-one", "--",
		supervisorProgram, "--flag",
	}
	if command.Path != filepath.Join(dir, "systemd-run") || !slices.Equal(command.Args, want) {
		t.Errorf("command = %s %v", command.Path, command.Args)
	}

	if !slices.Contains(command.Env, "XDG_RUNTIME_DIR="+dir) {
		t.Error("systemd-run can't find the user manager")
	}
}

// Safety: without a user manager, the command is refused before it starts.
func TestLeaveServiceWithoutUserManager(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)

	command, err := leave(t, dir, "/bin/false")
	if !errors.Is(err, workloads.ErrNoScope) {
		t.Fatalf("LeaveService() = %v", err)
	}

	if command.Path != supervisorProgram || len(command.Args) != 2 || command.Env != nil {
		t.Errorf("command = %s %v", command.Path, command.Args)
	}
}

// TestPrepareRefusesWithoutScope runs beside a stand-in supervisor, so Prepare
// reaches the Linux scope probe through the same entry point as the worker.
func TestPrepareRefusesWithoutScope(t *testing.T) {
	t.Parallel()

	const child = "AFAKT_TEST_PREPARE_SCOPE"
	if os.Getenv(child) == "1" {
		checkScopeRefusal(t)

		return
	}

	const name = "worker-test"

	worker, _ := testutil.InstallTestProgram(t, name, "afakt-workload-next")
	dir := filepath.Dir(worker)

	err := os.Symlink("/bin/false", filepath.Join(dir, "systemd-run"))
	if err != nil {
		t.Fatal(err)
	}

	command := exec.CommandContext(t.Context(), "./"+name,
		"-test.run=^TestPrepareRefusesWithoutScope$")
	command.Dir = dir
	command.Env = append(command.Environ(), child+"=1", "PATH="+dir)

	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("worker test: %v\n%s", err, output)
	}
}

func checkScopeRefusal(t *testing.T) {
	t.Helper()

	dir := t.TempDir()
	server := local.Server{Folders: func(context.Context) (folders.Folders, error) {
		var paths folders.Folders

		paths.State, paths.Assets = dir, filepath.Join(dir, "assets")

		return paths, nil
	}, Free: nil, VMImage: filepath.Join(dir, "unused-vm-image.tar")}

	var needs workloads.Preparation

	needs.Image = workloads.PrivateImage
	err := server.Prepare(t.Context(), needs, untouchedImage{t: t}, func(int64) {
		t.Error("image preparation started after the failed scope probe")
	})

	refusal, ok := errors.AsType[workloads.PreparationError](err)
	if !ok || refusal.Reason != domain.PreparationFailed || !errors.Is(err, workloads.ErrNoScope) ||
		!strings.Contains(err.Error(), "no systemd user manager") {
		t.Fatalf("Prepare() = %v, want a scope refusal", err)
	}
}

type untouchedImage struct{ t *testing.T }

func (image untouchedImage) Pull(context.Context, string) (workloads.ImagePull, error) {
	image.t.Error("the worker requested a private image pull")

	return workloads.ImagePull{}, os.ErrInvalid
}

func (image untouchedImage) Open(context.Context, string) (io.ReadCloser, error) {
	image.t.Error("the worker requested a private image file")

	return nil, os.ErrInvalid
}
