// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

const detachedLaunch = "AFAKT_TEST_DETACHED_LAUNCH"

// startedAsSupervisor reports whether a worker started the test binary as its
// supervisor: without arguments, in a folder that has a boot record. A supervisor
// gets no variable of the worker's that could say so.
func startedAsSupervisor() bool {
	_, err := os.Stat("spec")

	return len(os.Args) == 1 && err == nil
}

// superviseWithoutAMachine is the supervisor's program with no hypervisor. It
// returns the program's exit status.
func superviseWithoutAMachine() int {
	err := Serve(nil, func(string) hypervisor.Driver { return hypervisor.None{} })
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	return Status(err)
}

func prepareLaunch(t *testing.T, deadline time.Time) (Provider, workloads.Folder) {
	t.Helper()

	provider := managedProvider(t)
	provider.Logs, provider.Cache = t.TempDir(), t.TempDir()
	provider.Sockets = folderstest.Short(t)

	vmFiles := vmimagetest.VMFiles(runtime.GOARCH)
	for i := range vmFiles {
		if vmFiles[i].Name == baseDisk {
			vmFiles[i].Data = strings.Repeat("b", templateSize)
		}
	}

	vmFiles[len(vmFiles)-1].Data = vmimagetest.Sums(vmFiles[:len(vmFiles)-1])
	provider.VMImage = writeLocalVMArchive(t, vmFiles)
	provider.Assets = t.TempDir()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	provider.Binary = self

	err = errors.Join(
		writeSparse(filepath.Join(provider.Assets, scratchDisk), templateSize, true),
		writeSparse(filepath.Join(provider.Assets, workspaceDisk), templateSize, true),
		os.WriteFile(filepath.Join(provider.Assets, workspaceDisk)+newMark, nil, privateFile),
	)
	if err != nil {
		t.Fatal(err)
	}

	intent := anIntent()
	intent.WorkspaceBytes, intent.ScratchBytes = templateSize, templateSize
	intent.Image, intent.ImageDigest = launchImage(t, &provider)

	err = provider.Intend(intent)
	if err != nil {
		t.Fatal(err)
	}

	instance := onlyInstance(t, provider)

	err = provider.Received(instance, aReceipt(deadline))
	if err != nil {
		t.Fatal(err)
	}

	return provider, instance
}

// signingAccess gives a supervisor the document for a stand-in server, which signs the
// certificate that it needs before it starts a VM.
func signingAccess(t *testing.T, workloadID string) Reissue {
	t.Helper()

	access := workloadapitest.Signing(t, workloadID)

	return func(context.Context) (handover.Access, error) { return access, nil }
}

// A managed launch gives the supervisor its boot record, its log, the folder's
// lock and the worker's pipe in the way that this system takes them. So the
// supervisor starts, gets its document, and gets to the VM's start.
func TestLaunchReachesTheVM(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	provider, instance := prepareLaunch(t, time.Time{})

	var startedPID int

	provider.start = func(cmd *exec.Cmd) error {
		process.Group(cmd)

		err := process.Start(cmd)
		if err == nil && cmd.Process != nil {
			startedPID = cmd.Process.Pid
		}

		return err
	}

	t.Cleanup(func() {
		if startedPID > 1 {
			_ = process.KillGroup(context.WithoutCancel(t.Context()), startedPID)
		}
	})

	err := provider.RunInstance(ctx, instance, 1, free, signingAccess(t, instance.WorkloadID))
	if err == nil || !strings.Contains(err.Error(), hypervisor.ErrNone.Error()) {
		t.Fatalf("the launch ended with %v; want the VM's start: %v", err, hypervisor.ErrNone)
	}
}

// Safety: without a scope, the worker refuses the instance before it gets the images,
// and a launch starts no supervisor, and leaves no log and no lock.
func TestRefusalWithoutAScope(t *testing.T) {
	t.Parallel()

	provider, instance := prepareLaunch(t, time.Time{})
	provider.leave = func(context.Context, *exec.Cmd, string) error {
		return errors.Join(workloads.ErrNoScope, errGone)
	}

	err := provider.RunInstance(t.Context(), instance, 1, free,
		signingAccess(t, instance.WorkloadID))
	_, logged := os.Stat(provider.supervisorLog(instance.Dir))

	if !errors.Is(err, workloads.ErrNoScope) || !errors.Is(logged, os.ErrNotExist) ||
		onlyInstance(t, provider).Held ||
		!errors.Is(provider.CheckScope(t.Context()), workloads.ErrNoScope) {
		t.Errorf("RunInstance() = %v, and the log: %v", err, logged)
	}
}

// Safety: a managed launch asks the system to detach the supervisor from this
// program's job. Inside a job that forbids breakaway, it refuses before opening
// the supervisor's log or starting the supervisor.
func TestLaunchDetachesSupervisor(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	if os.Getenv(detachedLaunch) == "" {
		runInChildGroup(ctx, t)

		return
	}

	provider, instance := prepareLaunch(t, time.Time{})
	forbidsBreakaway := jobForbidsBreakaway(t, provider.Binary)

	if forbidsBreakaway {
		provider.leave = nil

		err := provider.CheckScope(ctx)
		if !errors.Is(err, workloads.ErrNoBreakaway) {
			t.Fatalf("CheckScope() = %v; want a refused breakaway", err)
		}
	}

	err := provider.RunInstance(ctx, instance, 1, free, signingAccess(t, instance.WorkloadID))
	if forbidsBreakaway {
		_, logged := os.Stat(provider.supervisorLog(instance.Dir))
		if !errors.Is(err, workloads.ErrNoBreakaway) || !errors.Is(logged, os.ErrNotExist) {
			t.Fatalf(
				"the launch ended with %v and log stat %v; want a refusal before opening the log",
				err,
				logged,
			)
		}

		return
	}

	if err == nil || !strings.Contains(err.Error(), hypervisor.ErrNone.Error()) {
		t.Fatalf("the launch ended with %v; want the VM's start: %v", err, hypervisor.ErrNone)
	}
}

func runInChildGroup(ctx context.Context, t *testing.T) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(ctx, "./self", "-test.run=^TestLaunchDetachesSupervisor$")
	cmd.Path, cmd.Args[0], cmd.Err = self, self, nil

	cmd.Env = append(os.Environ(), detachedLaunch+"=1")

	var out bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &out

	process.Group(cmd)

	err = process.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}

	pid := cmd.Process.Pid

	t.Cleanup(func() { _ = process.KillGroup(context.WithoutCancel(ctx), pid) })

	err = cmd.Wait()
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}

func jobForbidsBreakaway(t *testing.T, binary string) bool {
	t.Helper()

	control := new(exec.Cmd)
	control.Path, control.Args = binary, []string{binary, "-test.run=^$"}
	control.Env = []string{}

	process.Detach(control)

	err := control.Start()
	switch {
	case err == nil:
		_ = control.Wait()

		return false
	case errors.Is(err, os.ErrPermission):
		return true
	default:
		t.Fatal(err)

		return false
	}
}
