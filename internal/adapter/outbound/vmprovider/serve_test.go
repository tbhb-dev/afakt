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

// The guest formats the scratch disk on the host's word, so the host has to look
// at the very copy that it attaches.
func TestMachineChecksScratch(t *testing.T) {
	var plan boot

	plan.Assets, plan.Templates = t.TempDir(), t.TempDir()

	err := errors.Join(PrepareDisks(plan.Templates),
		os.WriteFile(filepath.Join(plan.Assets, baseDisk), nil, privateFile))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(t.TempDir())

	spec, err := plan.machine()
	if err != nil || !strings.Contains(spec.CommandLine, " afakt.scratch.blank=1 ") ||
		!strings.Contains(spec.CommandLine, " afakt.packs=fuse ") ||
		!strings.Contains(spec.CommandLine, fmt.Sprintf(" afakt.scratch=%d ", scratchSize)) ||
		!strings.Contains(spec.CommandLine, fmt.Sprintf(" afakt.work=%d ", workspaceSize)) {
		t.Fatalf("empty disks: %q, %v", spec.CommandLine, err)
	}

	for name, want := range map[string]int64{scratchDisk: diskSize, workspaceDisk: diskSize} {
		info, e := os.Stat(filepath.Join(plan.Templates, name))
		if e != nil || info.Size() != want {
			t.Fatalf("template %s: %v, %v", name, info, e)
		}
	}

	checkSigned(t, plan, spec)

	docker := plan
	docker.Spec.Resources.Docker = true
	_, err = docker.machine()

	if !errors.Is(err, workload.ErrUnsupported) {
		t.Fatalf("Docker: %v", err)
	}

	writeLate(t, filepath.Join(plan.Templates, scratchDisk))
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

func TestStorageSizes(t *testing.T) {
	sizes := rapid.SampledFrom([]int64{4 << 10, 1 << 20, diskSize})
	targets := rapid.SampledFrom([]int64{2 << 10, 2 << 20, workspaceSize, scratchSize})

	rapid.Check(t, func(draw *rapid.T) {
		plan := boot{
			Assets:    t.TempDir(),
			Templates: t.TempDir(),
			Managed:   rapid.Bool().Draw(draw, "managed"),
		}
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
			plan.Spec.Workspace = &workload.Workspace{ArtifactDigest: "abc"}
			workPath = filepath.Join(plan.Templates, "workspaces", "abc.ext4")
			err = errors.Join(err, os.MkdirAll(filepath.Dir(workPath), privateDir),
				writeSparse(workPath, srcWork, workBlank))
		}

		if err != nil {
			draw.Fatal(err)
		}

		t.Chdir(t.TempDir())

		_, args, err := plan.storage(wantScratch, wantWork)
		if err != nil {
			draw.Fatal(err)
		}

		expScratch, expWork := max(srcScratch, wantScratch), srcWork
		if !plan.Managed && !artifact && marked && workBlank {
			expWork = max(srcWork, wantWork)
		}

		checkDiskState(draw, scratchPath, scratchDisk, srcScratch, expScratch, true)
		checkDiskState(draw, workPath, workDisk, srcWork, expWork, workBlank)

		fields := strings.Fields(args)
		if !slices.Contains(fields, fmt.Sprintf("afakt.scratch=%d", expScratch)) ||
			!slices.Contains(fields, fmt.Sprintf("afakt.work=%d", expWork)) {
			draw.Fatalf("args %q missing scratch=%d work=%d", args, expScratch, expWork)
		}
	})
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

func checkDiskState(draw *rapid.T, src, dst string, srcSize, dstSize int64, empty bool) {
	srcInfo, srcErr := os.Stat(src)
	dstInfo, dstErr := os.Stat(dst)
	if srcErr != nil || dstErr != nil || srcInfo.Size() != srcSize || dstInfo.Size() != dstSize {
		draw.Fatalf("sizes %s=%v(want %d) %s=%v(want %d) err=%v/%v",
			src, srcInfo, srcSize, dst, dstInfo, dstSize, srcErr, dstErr)
	}

	file, err := os.Open(dst) //nolint:gosec // Test directory path.
	if err != nil {
		draw.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	if !empty {
		var mark [2]byte
		if _, err = file.ReadAt(mark[:], 1024); err != nil || string(mark[:]) != "fs" {
			draw.Fatalf("copy %s lost data: %q, %v", dst, mark, err)
		}

		return
	}

	if blank, blankErr := blankDisk(dst); blankErr != nil || !blank {
		draw.Fatalf("copy %s not blank: %v, %v", dst, blank, blankErr)
	}

	var buf, zero [16]byte
	for _, off := range []int64{0, min(srcSize, dstSize-16), dstSize - 16} {
		if _, err = file.ReadAt(buf[:], off); err != nil || !bytes.Equal(buf[:], zero[:]) {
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

		disk, err := plan.clone(dest)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(disk, []byte("changed"), privateFile)
		if err != nil {
			t.Fatal(err)
		}

		_, replaced := plan.clone(dest)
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

	_, _, err = plan.storage(scratchSize, workspaceSize)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{scratchDisk, workDisk} {
		file, openErr := os.OpenFile(name, os.O_RDWR, 0) //nolint:gosec // Test directory path.
		if openErr != nil {
			t.Fatal(openErr)
		}

		_, writeErr := file.WriteAt([]byte(originalWork), 0)
		writeErr = errors.Join(writeErr, file.Close())
		if writeErr != nil {
			t.Fatal(writeErr)
		}
	}

	_, _, err = plan.storage(scratchSize*2, workspaceSize*2)
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("second storage: got %v, want %v", err, os.ErrExist)
	}

	for name, want := range map[string]int64{scratchDisk: scratchSize, workDisk: workspaceSize} {
		checkDiskContents(t, name, want)
	}
}

func checkDiskContents(t *testing.T, name string, wantSize int64) {
	t.Helper()

	file, err := os.Open(name) //nolint:gosec // Test directory path.
	if err != nil {
		t.Fatal(err)
	}

	info, statErr := file.Stat()
	buf := make([]byte, len(originalWork))
	_, readErr := file.ReadAt(buf, 0)

	err = errors.Join(readErr, file.Close())
	if statErr != nil || err != nil || info.Size() != wantSize || string(buf) != originalWork {
		t.Fatalf("second start changed %s: %v %q %v", name, info, buf, errors.Join(statErr, err))
	}
}
