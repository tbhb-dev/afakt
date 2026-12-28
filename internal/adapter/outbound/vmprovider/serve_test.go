// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private boot listener.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const bootOwnerID = "workload"

// The guest formats the scratch disk on the host's word, so the host has to look
// at the very copy that it attaches.
func TestMachineChecksScratch(t *testing.T) {
	var plan boot

	plan.Assets, plan.Templates = t.TempDir(), t.TempDir()
	sizes := workload.DiskSizes{Workspace: 64 << 30, Scratch: 32 << 30}
	plan.Spec.Resources.Disks = sizes

	err := errors.Join(PrepareDisks(plan.Templates),
		os.WriteFile(filepath.Join(plan.Assets, baseDisk), nil, privateFile))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(t.TempDir())

	spec, err := plan.machine(t.Context())
	if err != nil {
		t.Fatalf("empty disks: %q, %v", spec.CommandLine, err)
	}

	for _, argument := range []string{
		" afakt.scratch.blank=1 ", " afakt.packs=none ",
		fmt.Sprintf(" afakt.scratch=%d ", sizes.Scratch), fmt.Sprintf(" afakt.work=%d ", sizes.Workspace),
	} {
		if !strings.Contains(spec.CommandLine, argument) {
			t.Fatalf("empty disks: %q is missing %q", spec.CommandLine, argument)
		}
	}

	checkTemplates(t, plan.Templates)
	checkSigned(t, plan, spec)

	docker := plan
	docker.Spec.Resources.Docker = true
	_, err = docker.machine(t.Context())

	if !errors.Is(err, workload.ErrUnsupported) {
		t.Fatalf("Docker: %v", err)
	}

	writeLate(t, filepath.Join(plan.Templates, scratchDisk))
	t.Chdir(t.TempDir())

	spec, err = plan.machine(t.Context())
	if !errors.Is(err, errScratch) || spec.Disks != nil {
		t.Fatalf("a scratch disk with data: %+v, %v", spec, err)
	}
}

func checkTemplates(t *testing.T, templates string) {
	t.Helper()

	for _, name := range []string{scratchDisk, workspaceDisk} {
		info, err := os.Stat(filepath.Join(templates, name))
		if err != nil || info.Size() != diskSize {
			t.Fatalf("template %s: %v, %v", name, info, err)
		}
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

	owner := workload.Owner{WorkloadID: bootOwnerID, Generation: 1}
	fence := new(authority)
	fence.owner = owner

	local, remote := net.Pipe()

	t.Cleanup(func() { _ = local.Close(); _ = remote.Close() })

	go func() {
		var reply [1]byte
		for {
			_, err := remote.Read(reply[:])
			if err != nil {
				return
			}
		}
	}()

	if !fence.apply(local, [1]byte{'S'}, owner) || !fence.apply(local, [1]byte{'K'}, owner) {
		t.Fatal("the launching owner couldn't stop the boot")
	}

	adopting := new(authority)
	adopting.owner = owner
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

	owner := workload.Owner{WorkloadID: bootOwnerID, Generation: 1}
	fence := new(authority)
	fence.owner = owner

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

			machine := new(endingVM)
			machine.exited = make(chan workload.VMExit, 1)

			if test.failed {
				machine.exited <- workload.VMExit{Status: -1, Reason: workload.VMFailed}
			}

			stopping := newHalt()
			stopping.stop()

			err := supervise(machine, guestThat(saves), stopping, time.Second, io.Discard)
			// A VM that failed can win over the request, and then nothing saves.
			saved := test.failed || stopping.saved
			if !errors.Is(err, test.want) || !machine.destroyed.Load() || !saved {
				t.Fatalf("supervise: %v, destroyed %v", err, machine.destroyed.Load())
			}
		})
	}

	t.Run("signed in", func(t *testing.T) {
		t.Parallel()
		checkGuestFinish(t, nil)
	})
	t.Run("boot canceled", func(t *testing.T) {
		t.Parallel()
		checkGuestFinish(t, context.Canceled)
	})
}

func checkGuestFinish(t *testing.T, bootErr error) {
	t.Helper()

	var plan boot

	room, stopping := newReception(), newHalt()
	stopping.force()
	stopping.stop()

	machine := new(endingVM)
	machine.exited = make(chan workload.VMExit, 1)

	var attached attachment

	finish := plan.finish(room, attached, stopping)

	over := make(chan struct{})
	defer close(over)

	err := finish(
		machine,
		guestThat(saves),
		newMainExit(),
		over,
		nil,
		func() error { return bootErr },
	)
	if !errors.Is(err, bootErr) {
		t.Fatalf("finish after sign-in: %v, want %v", err, bootErr)
	}

	ready := false

	select {
	case <-room.ready:
		ready = true
	default:
	}

	if started := bootErr == nil; ready != started || machine.destroyed.Load() != started {
		t.Fatalf(
			"boot error %v: room ready %v, destroyed %v",
			bootErr,
			ready,
			machine.destroyed.Load(),
		)
	}
}

func TestStorageSizes(t *testing.T) {
	sizes := rapid.SampledFrom([]int64{4 << 10, diskSize, 64 << 30})
	targets := rapid.SampledFrom([]int64{2 << 30, 32 << 30, 64 << 30, 1 << 40})

	rapid.Check(t, func(draw *rapid.T) {
		var plan boot

		plan.Assets, plan.Templates = t.TempDir(), t.TempDir()
		plan.Managed = rapid.Bool().Draw(draw, "managed")

		artifact := rapid.Bool().Draw(draw, "artifact")
		marked := rapid.Bool().Draw(draw, "marked")
		workBlank := rapid.Bool().Draw(draw, "workBlank")
		srcScratch, srcWork := sizes.Draw(draw, "srcS"), sizes.Draw(draw, "srcW")
		wantScratch, wantWork := targets.Draw(draw, "wantS"), targets.Draw(draw, "wantW")
		workPath := filepath.Join(plan.Templates, workspaceDisk)
		scratchPath := filepath.Join(plan.Templates, scratchDisk)

		err := errors.Join(
			os.WriteFile(filepath.Join(plan.Assets, baseDisk), nil, privateFile),
			writeSparse(scratchPath, srcScratch, true),
			writeSparse(workPath, srcWork, workBlank),
		)
		if marked {
			err = errors.Join(err, os.WriteFile(workPath+newMark, nil, privateFile))
		}

		if artifact {
			plan.Spec.Workspace = &workload.Workspace{ArtifactDigest: "abc", GitRef: ""}
			workPath = filepath.Join(plan.Templates, "workspaces", "abc.ext4")
			err = errors.Join(err, os.MkdirAll(filepath.Dir(workPath), privateDir),
				writeSparse(workPath, srcWork, workBlank))
		}

		if err != nil {
			draw.Fatal(err)
		}

		t.Chdir(t.TempDir())

		_, args, err := plan.storage(t.Context(), wantScratch, wantWork)
		if err != nil {
			draw.Fatal(err)
		}

		expScratch, expWork := max(srcScratch, wantScratch), srcWork
		if !plan.Managed && !artifact && marked && workBlank {
			expWork = max(srcWork, wantWork)
		}

		checkDiskState(draw, scratchPath, scratchDisk, srcScratch, expScratch, true)
		checkDiskState(draw, workPath, workDisk, srcWork, expWork, workBlank)

		checkDiskArgs(draw, args, expScratch, expWork)
	})
}

// A boot record can hold any size.
func TestGrowthLimits(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "copy")

	err := writeSparse(path, diskSize, true)
	if err != nil {
		t.Fatal(err)
	}

	for _, size := range []int64{0, 2<<30 - 1, 1<<40 + 1} {
		err := growDisk(path, size)

		info, statErr := os.Stat(path)
		if !errors.Is(err, os.ErrInvalid) || statErr != nil || info.Size() != diskSize {
			t.Fatalf("grow to %d: got %v, %v, %v", size, err, info, statErr)
		}
	}
}

func checkDiskArgs(draw *rapid.T, args string, scratch, work int64) {
	draw.Helper()

	fields := strings.Fields(args)
	if !slices.Contains(fields, fmt.Sprintf("afakt.scratch=%d", scratch)) ||
		!slices.Contains(fields, fmt.Sprintf("afakt.work=%d", work)) {
		draw.Fatalf("args %q missing scratch=%d work=%d", args, scratch, work)
	}
}

func writeSparse(path string, size int64, empty bool) error {
	err := errors.Join(os.WriteFile(path, nil, privateFile), os.Truncate(path, size))
	if err != nil || empty {
		return err
	}

	file, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // Test directory path.
	if err != nil {
		return errors.Join(err)
	}

	_, err = file.WriteAt([]byte("fs"), 1024)

	return errors.Join(err, file.Close())
}

func checkDiskSizes(draw *rapid.T, src, dst string, srcSize, dstSize int64) {
	draw.Helper()

	srcInfo, srcErr := os.Stat(src)
	dstInfo, dstErr := os.Stat(dst)

	if srcErr != nil || dstErr != nil || srcInfo.Size() != srcSize || dstInfo.Size() != dstSize {
		draw.Fatalf("sizes %s=%v(want %d) %s=%v(want %d) err=%v/%v",
			src, srcInfo, srcSize, dst, dstInfo, dstSize, srcErr, dstErr)
	}
}

func checkDiskState(draw *rapid.T, src, dst string, srcSize, dstSize int64, empty bool) {
	draw.Helper()
	checkDiskSizes(draw, src, dst, srcSize, dstSize)

	file, err := os.Open(dst) //nolint:gosec // Test directory path.
	if err != nil {
		draw.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	if !empty {
		var mark [2]byte

		_, err = file.ReadAt(mark[:], 1024)
		if err != nil || string(mark[:]) != "fs" {
			draw.Fatalf("copy %s lost data: %q, %v", dst, mark, err)
		}

		return
	}

	blank, blankErr := blankDisk(dst)
	if blankErr != nil || !blank {
		draw.Fatalf("copy %s not blank: %v, %v", dst, blank, blankErr)
	}

	var buf, zero [16]byte
	for _, off := range []int64{0, min(srcSize, dstSize-16), dstSize - 16} {
		_, err = file.ReadAt(buf[:], off)
		if err != nil || !bytes.Equal(buf[:], zero[:]) {
			draw.Fatalf("copy %s at %d: %q, %v", dst, off, buf, err)
		}
	}
}

// The copies can change without altering their templates. A second clone
// refuses the destination and preserves its contents.
func TestStorageCopies(t *testing.T) {
	const size = 4 << 10

	var plan boot

	plan.Templates = t.TempDir()

	t.Chdir(t.TempDir())

	for template, dest := range map[string]string{scratchDisk: scratchDisk, workspaceDisk: workDisk} {
		source := filepath.Join(plan.Templates, template)

		err := writeSparse(source, size, true)
		if err != nil {
			t.Fatal(err)
		}

		disk, err := plan.clone(t.Context(), dest)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(disk, []byte("changed"), privateFile)
		if err != nil {
			t.Fatal(err)
		}

		_, replaced := plan.clone(t.Context(), dest)
		blank, blankErr := blankDisk(source)
		data, readErr := os.ReadFile(filepath.Clean(disk))

		if !errors.Is(replaced, os.ErrExist) || !blank || string(data) != "changed" ||
			errors.Join(blankErr, readErr) != nil {
			t.Fatalf("%s: clone: %v, template: %t, %v, copy: %q, %v",
				template, replaced, blank, blankErr, data, readErr)
		}
	}
}

// A second start in a workload directory leaves its existing disks untouched.
func TestStorageSecondStartLeavesDisks(t *testing.T) {
	var plan boot

	plan.Assets, plan.Templates = t.TempDir(), t.TempDir()

	err := errors.Join(PrepareDisks(plan.Templates),
		os.WriteFile(filepath.Join(plan.Assets, baseDisk), nil, privateFile))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(t.TempDir())

	sizes := workload.DefaultDiskSizes()

	_, _, err = plan.storage(t.Context(), sizes.Scratch, sizes.Workspace)
	if err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	for _, name := range []string{scratchDisk, workDisk} {
		file, err := root.OpenFile(name, os.O_RDWR, 0)
		if err == nil {
			_, err = file.WriteAt([]byte(originalWork), 0)
			err = errors.Join(err, file.Close())
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	_, _, err = plan.storage(t.Context(), sizes.Scratch*2, sizes.Workspace*2)
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("second storage: got %v, want %v", err, os.ErrExist)
	}

	checkUnchangedDisk(t, root, scratchDisk, sizes.Scratch, originalWork)
	checkUnchangedDisk(t, root, workDisk, sizes.Workspace, originalWork)
}

func checkUnchangedDisk(t *testing.T, root *os.Root, name string, size int64, contents string) {
	t.Helper()

	info, statErr := root.Stat(name)

	var buf [4]byte

	file, readErr := root.Open(name)
	if readErr == nil {
		_, readErr = file.ReadAt(buf[:], 0)
		readErr = errors.Join(readErr, file.Close())
	}

	if statErr != nil || readErr != nil || info.Size() != size || string(buf[:]) != contents {
		t.Fatalf("second start changed %s: %v %q %v/%v", name, info, buf, statErr, readErr)
	}
}
