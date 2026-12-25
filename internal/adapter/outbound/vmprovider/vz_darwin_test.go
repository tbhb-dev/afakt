// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private boot listener.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// The guest formats the scratch disk on the host's word, so the host has to look
// at the very copy that it attaches.
//
//nolint:paralleltest // The supervisor makes the disks in its working folder.
func TestMachineChecksScratch(t *testing.T) {
	var plan boot

	plan.Assets = t.TempDir()

	err := errors.Join(PrepareDisks(plan.Assets),
		os.WriteFile(filepath.Join(plan.Assets, baseDisk), nil, privateFile))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(t.TempDir())

	spec, err := plan.machine()
	if err != nil || !strings.Contains(spec.CommandLine, " afakt.scratch.blank=1 ") ||
		!strings.Contains(spec.CommandLine, " afakt.packs=fuse ") {
		t.Fatalf("empty disks: %q, %v", spec.CommandLine, err)
	}

	checkSigned(t, plan, spec)

	docker := plan
	docker.Spec.Resources.Docker = true
	_, err = docker.machine()

	if !errors.Is(err, workload.ErrUnsupported) {
		t.Fatalf("Docker: %v", err)
	}

	writeLate(t, filepath.Join(plan.Assets, scratchDisk))
	t.Chdir(t.TempDir())

	spec, err = plan.machine()
	if !errors.Is(err, errScratch) || spec.Disks != nil {
		t.Fatalf("a scratch disk with data: %+v, %v", spec, err)
	}
}

// checkSigned checks that only the user can read the file with the guest's key, that
// it replaces one that a crash left, and that it goes.
func checkSigned(t *testing.T, plan boot, spec workload.Machine) {
	t.Helper()

	for range 2 {
		err := os.WriteFile(filepath.Join(plan.Assets, "initrd"), nil, privateFile)
		_, signErr := sign(&spec)
		folder, folderErr := os.Stat(bootDir)
		file, fileErr := os.Stat(spec.Initrd)

		err = errors.Join(err, signErr, folderErr, fileErr)
		private := folder != nil && folder.Mode().Perm() == privateDir &&
			file != nil && file.Mode().Perm() == privateFile && file.Size() > 0

		if err != nil || !private {
			t.Fatal(folder, file, err)
		}

		spec.Initrd = filepath.Join(plan.Assets, "initrd")
	}

	discardSigned()

	left, err := os.ReadDir(bootDir)
	if err != nil || len(left) != 0 {
		t.Fatalf("left in the folder: %v, %v", left, err)
	}
}

// The launching owner can stop a boot it hasn't adopted. A shutdown that's
// waiting on the guest doesn't block a kill.
func TestAuthorityDuringBoot(t *testing.T) {
	t.Parallel()

	owner := workload.Owner{WorkloadID: "workload", Generation: 1}
	fence := &authority{owner: owner}
	local, remote := net.Pipe()

	t.Cleanup(func() { _ = local.Close(); _ = remote.Close() })

	go func() {
		var reply [1]byte
		for {
			if _, err := remote.Read(reply[:]); err != nil {
				return
			}
		}
	}()

	if !fence.apply(local, [1]byte{'S'}, owner) || !fence.apply(local, [1]byte{'K'}, owner) {
		t.Fatal("the launching owner couldn't stop the boot")
	}

	adopting := &authority{owner: owner}
	adopting.apply(local, [1]byte{'B'}, owner)

	if !adopting.adopted {
		t.Fatal("the launching owner couldn't adopt")
	}
}

func TestHaltReportsTheSync(t *testing.T) {
	t.Parallel()

	for saved, want := range map[bool]byte{true: savedResult, false: 'u'} {
		stopping := newHalt()
		local, remote := net.Pipe()

		go stopping.request(false, local)

		var reply [2]byte

		_, err := io.ReadFull(remote, reply[:1])
		<-stopping.stopped.Done()

		settled := make(chan struct{})
		go func() { stopping.settle(saved); close(settled) }()

		if err == nil {
			_, err = io.ReadFull(remote, reply[1:])
		}

		if err != nil || reply != [2]byte{'S', want} || stopping.forced.Err() != nil {
			t.Fatalf("saved %v: %q, %v", saved, reply, err)
		}

		<-settled

		_ = remote.SetReadDeadline(time.Now().Add(stopLimit))

		// Nothing waits for a reply now, so a shutdown isn't accepted.
		go func() { stopping.request(false, local); _ = local.Close() }()

		count, err := remote.Read(reply[:])
		if count != 0 || !errors.Is(err, io.EOF) {
			t.Fatalf("after the end: %q, %v", reply[:count], err)
		}

		_ = remote.Close()
	}
}

// A managed shutdown's command arrives under a deadline that the save outlasts.
func TestSaveOutlastsTheCommand(t *testing.T) {
	t.Parallel()

	owner := workload.Owner{WorkloadID: "workload", Generation: 1}
	fence := &authority{owner: owner}
	stopping := newHalt()
	local, remote := net.Pipe()

	t.Cleanup(func() { _ = local.Close(); _ = remote.Close() })

	go fence.command(local, stopping.request)

	_ = remote.SetDeadline(time.Now().Add(resultLimit))
	_, err := remote.Write([]byte{'S'})
	if err == nil {
		err = json.NewEncoder(remote).Encode(owner)
	}

	var reply [2]byte
	if err == nil {
		_, err = io.ReadFull(remote, reply[:1])
	}

	time.AfterFunc(stopLimit+time.Second, func() { stopping.settle(true) })

	if err == nil {
		_, err = io.ReadFull(remote, reply[1:])
	}

	if err != nil || reply != [2]byte{'S', savedResult} {
		t.Fatalf("reply %q: %v", reply, err)
	}
}

// endingVM is a VM whose guest never powers it off.
type endingVM struct {
	exited    chan workload.VMExit
	destroyed atomic.Bool
}

func (*endingVM) Guest() net.Listener              { return new(net.TCPListener) }
func (v *endingVM) Exited() <-chan workload.VMExit { return v.exited }

func (v *endingVM) Destroy(context.Context) error {
	v.destroyed.Store(true)

	return nil
}

// The supervisor doesn't leave a VM running, and reports one that failed.
func TestSuperviseEndsTheVM(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		failed bool
		want   error
	}{
		"saved and stuck": {failed: false, want: nil},
		"failed":          {failed: true, want: errVMFailed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			vm := &endingVM{exited: make(chan workload.VMExit, 1)}
			if test.failed {
				vm.exited <- workload.VMExit{Status: -1, Reason: workload.VMFailed}
			}

			stopping := newHalt()
			stopping.stop()

			err := supervise(vm, guestThat(saves), stopping, pingEvery, io.Discard)
			// A VM that failed can win over the request, and then nothing saves.
			saved := test.failed || stopping.saved
			if !errors.Is(err, test.want) || !vm.destroyed.Load() || !saved {
				t.Fatalf("supervise: %v, destroyed %v", err, vm.destroyed.Load())
			}
		})
	}
}
