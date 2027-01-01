// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These boot a workload's machine, up to where the hypervisor would take it, with
// the shape of files that HCS takes. CI's Windows job picks them by their name.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/hypervisortest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/vmfiles"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files/filestest"
)

const (
	templateSize = 8 << 10
	grownSize    = 16 << 10
	standInName  = "kernel"
	// sizedArguments is what a guest is told about its two writable disks.
	sizedArguments = " afakt.scratch=%d afakt.scratch.blank=1 afakt.work=%d "
)

// instancePlan is a plan with stand-ins for the images, which every workload shares.
func instancePlan(t *testing.T) boot {
	t.Helper()

	var plan boot

	plan.Assets, plan.Templates = t.TempDir(), t.TempDir()
	plan.Image.Disk = filepath.Join(t.TempDir(), "image.erofs")
	plan.files = vmfiles.FixedVHD
	plan.Spec.Labels = map[string]string{idLabel: "workload_01made0up"}
	plan.Spec.Resources.Disks = workloads.DiskSizes{Workspace: grownSize, Scratch: grownSize}

	newWorkspace := filepath.Join(plan.Templates, workspaceDisk) + newMark
	for path, data := range map[string][]byte{
		filepath.Join(plan.Assets, standInName): []byte(standInName),
		filepath.Join(plan.Assets, "initrd"):    []byte("initrd"),
		filepath.Join(plan.Assets, baseDisk):    bytes.Repeat([]byte("b"), templateSize),
		plan.Image.Disk:                         bytes.Repeat([]byte("i"), templateSize),
		newWorkspace:                            nil,
	} {
		err := os.WriteFile(path, data, privateFile)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := errors.Join(
		writeSparse(filepath.Join(plan.Templates, scratchDisk), templateSize, true),
		writeSparse(filepath.Join(plan.Templates, workspaceDisk), templateSize, true),
	)
	if err != nil {
		t.Fatal(err)
	}

	return plan
}

func contents(path string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Clean(path))

	return data, errors.Join(err)
}

func machineFiles(spec workloads.Machine) []string {
	all := make([]string, 0, len(spec.Disks)+2)
	all = append(all, spec.Kernel, spec.Initrd)

	for _, disk := range spec.Disks {
		all = append(all, disk.Path)
	}

	return all
}

// Safety: two workloads never get the same file, and what a VM gets of the
// shared images is a whole copy.
func TestInstanceFilesAreOneVMsOwn(t *testing.T) {
	plan := instancePlan(t)

	t.Chdir(t.TempDir())
	first := boundMachine(t, plan)

	t.Chdir(t.TempDir())
	second := boundMachine(t, plan)

	for _, path := range first {
		if slices.Contains(second, path) {
			t.Fatalf("another VM gets %s", path)
		}
	}
}

// boundMachine boots the machine of the workload in the working folder, checks
// the copies of the shared images, and returns where its files are.
func boundMachine(t *testing.T, plan boot) []string {
	t.Helper()

	spec, _, err := plan.signedMachine(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	copies := map[string]string{standInName: spec.Kernel}

	for _, disk := range spec.Disks {
		copies[disk.Name] = disk.Path

		if filepath.Ext(disk.Path) != ".vhd" {
			t.Errorf("%s isn't named as a VHD", disk.Path)
		}
	}

	for name, source := range map[string]string{
		standInName: filepath.Join(plan.Assets, standInName),
		baseDisk:    filepath.Join(plan.Assets, baseDisk),
		"image":     plan.Image.Disk,
	} {
		want, wantErr := contents(source)
		got, gotErr := contents(copies[name])

		if errors.Join(wantErr, gotErr) != nil || !bytes.HasPrefix(got, want) {
			t.Errorf("%s: a copy of %d bytes from %d: %v, %v",
				name, len(got), len(want), wantErr, gotErr)
		}
	}

	files := machineFiles(spec)

	for index, path := range files {
		full, err := filepath.Abs(path)
		if err != nil || !filepath.IsLocal(path) {
			t.Fatalf("%s isn't in the workload's folder: %v", path, err)
		}

		files[index] = full
	}

	return files
}

// keptWorkload is one workload's folder, and what its instances have written.
type keptWorkload struct {
	plan   boot
	dir    string
	spec   workloads.Machine
	booted bool
	// data is what the workspace disk has to hold.
	data []byte
}

// boot starts an instance, and checks what it gets.
func (w *keptWorkload) boot(draw *rapid.T) {
	if w.booted {
		draw.Skip("a VM runs")
	}

	spec, _, err := w.plan.signedMachine(context.Background())
	if err != nil {
		draw.Fatal(err)
	}

	discardSigned() // As the guest's sign-in does.

	w.spec, w.booted = spec, true
	w.check(draw)
}

// check looks at the disks and the command line of the instance that runs.
func (w *keptWorkload) check(draw *rapid.T) {
	disks := map[string]string{}
	for _, disk := range w.spec.Disks {
		disks[disk.Name] = disk.Path
	}

	empty, emptyErr := contents(disks[scratchDisk])
	got, gotErr := contents(disks[workDisk])

	if errors.Join(emptyErr, gotErr) != nil || len(got) != grownSize+512 ||
		!bytes.Equal(got[:grownSize], w.data) {
		draw.Fatalf("the workspace disk lost data: %d bytes, %v, %v", len(got), emptyErr, gotErr)
	}

	if len(empty) != grownSize+512 || !bytes.Equal(empty[:grownSize], make([]byte, grownSize)) {
		draw.Fatalf("the scratch disk of a new instance has %d bytes, or data", len(empty))
	}

	// The guest is told sizes without the footer, and formats only a new disk.
	blank := bytes.Equal(w.data, make([]byte, grownSize))
	sizes := fmt.Sprintf(sizedArguments, grownSize, grownSize)

	if !strings.Contains(w.spec.CommandLine, sizes) ||
		strings.HasSuffix(w.spec.CommandLine, FirstBoot) != blank {
		draw.Fatalf("blank %t: %q", blank, w.spec.CommandLine)
	}
}

// write is the guest writing to its disks, anywhere up to their last sector.
func (w *keptWorkload) write(draw *rapid.T) {
	if !w.booted {
		draw.Skip("no VM runs")
	}

	offset := rapid.IntRange(0, grownSize/512-1).Draw(draw, "sector") * 512
	part := []byte("conectix")

	for _, disk := range w.spec.Disks {
		if disk.ReadOnly {
			continue
		}

		file, err := os.OpenFile(filepath.Clean(disk.Path), os.O_WRONLY, 0)
		if err != nil {
			draw.Fatal(err)
		}

		_, err = file.WriteAt(part, int64(offset))

		err = errors.Join(err, file.Close())
		if err != nil {
			draw.Fatal(err)
		}
	}

	copy(w.data[offset:], part)
}

// end is the VM's end: its copies go, and the workspace disk stays, raw.
func (w *keptWorkload) end(draw *rapid.T) {
	if !w.booted {
		draw.Skip("no VM runs")
	}

	w.booted = false

	err := discardBoot(w.dir, w.plan.files)
	if err != nil {
		draw.Fatal(err)
	}

	left, err := os.ReadDir(w.dir)
	names := make([]string, 0, len(left))

	for _, entry := range left {
		names = append(names, entry.Name())
	}

	got, gotErr := contents(filepath.Join(w.dir, "work.vhd"))
	if errors.Join(err, gotErr) != nil || !slices.Equal(names, []string{"work.vhd"}) ||
		!bytes.Equal(got, w.data) {
		draw.Fatalf("after the VM: %v, %d bytes, %v, %v", names, len(got), err, gotErr)
	}
}

// crash ends the VM with its supervisor, so nothing is cleaned up.
func (w *keptWorkload) crash(*rapid.T) { w.booted = false }

// Safety: the workspace disk keeps its data from instance to instance, also after
// a crash that left its footer, and a new one is still formatted. Liveness: once
// the VM is gone, only that disk is left.
func TestInstanceFilesKeepTheWorkspace(t *testing.T) {
	plan := instancePlan(t)

	rapid.Check(t, func(draw *rapid.T) {
		var workload keptWorkload

		workload.plan, workload.dir, workload.data = plan, t.TempDir(), make([]byte, grownSize)
		t.Chdir(workload.dir)
		workload.boot(draw)

		draw.Repeat(map[string]func(*rapid.T){
			"boot": workload.boot, "write": workload.write,
			"end": workload.end, "crash": workload.crash,
		})
	})
}

const (
	endedDiskSize   = 4 << 20
	endedDataOffset = 2 << 20
	endedPayload    = "workspace-data"
)

type endMode struct {
	name      string
	stop      bool
	failStart bool
}

// Properties 1, 2, 3: After a workload ends by itself, by a stop, or by a failed
// start, its kept disk is released while preserving every byte, and nothing is
// released while a VM has the disk.
func TestEndedWorkloadsReleaseDisk(t *testing.T) {
	t.Chdir(t.TempDir())

	checkEndedWorkload(t, endMode{name: "by itself", stop: false, failStart: false})
	checkEndedWorkload(t, endMode{name: "by a stop", stop: true, failStart: false})
	checkEndedWorkload(t, endMode{name: "failed start", stop: false, failStart: true})
}

func checkEndedWorkload(t *testing.T, mode endMode) {
	t.Helper()

	workPath := prepareEndedWorkload(t, endedDiskSize)

	err := runEndedWorkload(t, workPath, mode, endedPayload)
	if mode.stop && err != nil || mode.failStart && err == nil {
		t.Fatalf("%s: serve err = %v", mode.name, err)
	}

	verifyKeptDisk(t, workPath, !mode.failStart)
	assertDiskReleased(t, workPath, true)

	if !mode.stop && !mode.failStart {
		_ = runEndedWorkload(t, workPath, mode, "")
		verifyKeptDisk(t, workPath, true)
	}
}

func assertDiskReleased(t *testing.T, path string, wantSparse bool) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil || !filestest.HasSparseness(info, wantSparse) {
		t.Fatalf("%s: want sparse=%t: %v", path, wantSparse, err)
	}
}

func verifyKeptDisk(t *testing.T, path string, checkData bool) {
	t.Helper()

	got, err := contents(path)
	if err != nil || int64(len(got)) != endedDiskSize ||
		(checkData && string(got[endedDataOffset:endedDataOffset+len(endedPayload)]) != endedPayload) {
		t.Fatalf("%s: len=%d err=%v", path, len(got), err)
	}
}

func prepareEndedWorkload(t *testing.T, logicalSize int64) string {
	t.Helper()

	_, instance := claimedInstance(t, time.Time{})
	plan := instancePlan(t)
	plan.Managed, plan.Spec.ImageRef, plan.Key = true, fixtureImage, make([]byte, 32)
	plan.Spec.Resources.Disks = workloads.DiskSizes{Workspace: logicalSize, Scratch: logicalSize}

	move := func(name string) error {
		return os.Rename(filepath.Join(plan.Templates, name), filepath.Join(plan.Assets, name))
	}

	imgJSON, err := json.Marshal(plan.Image)

	err = errors.Join(
		err, move(scratchDisk), move(workspaceDisk), move(workspaceDisk+newMark),
		os.MkdirAll(filepath.Join(plan.Assets, "oci", "blobs"), privateDir),
		writeBoot(instance.Dir, plan),
		os.WriteFile(filepath.Join(instance.Dir, imageSettings), imgJSON, privateFile),
		writeRecord(atomicfile.Writer{Fail: nil}, instance.Dir, attemptRecord,
			attempted{ManagedInstance: anInstance(), Boot: "fixture", Run: 1}),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(instance.Dir)

	return filepath.Join(instance.Dir, vmfiles.Host().DiskName(workDisk))
}

func runEndedWorkload(t *testing.T, workPath string, mode endMode, payload string) error {
	t.Helper()

	input, err := os.Open("spec")
	if err != nil {
		t.Fatal(err)
	}

	oldStdin := os.Stdin
	os.Stdin = input

	defer func() { os.Stdin = oldStdin; _ = input.Close() }()

	stopping, machine := newHalt(), newEndingVM()
	end := workloads.VMExit{Status: 0, Reason: workloads.VMStopped}
	drv := func(string) hypervisor.Driver {
		if mode.failStart {
			return hypervisor.None{}
		}

		return hypervisortest.Driver{None: hypervisor.None{}, Machine: machine}
	}

	supervise := func(_ context.Context, _ Boot) (Session, error) {
		assertDiskReleased(t, workPath, false)

		if payload != "" {
			file, openErr := os.OpenFile(filepath.Clean(workPath), os.O_WRONLY, 0)
			if openErr != nil {
				return nil, errors.Join(openErr)
			}

			_, writeErr := file.WriteAt([]byte(payload), endedDataOffset)

			writeErr = errors.Join(writeErr, file.Close())
			if writeErr != nil {
				return nil, writeErr
			}
		}

		if mode.stop {
			stopping.stop()
		} else {
			machine.exited <- end
		}

		exit := func(context.Context) error {
			machine.exited <- end

			return nil
		}

		return guestThat(exit), nil
	}

	return serve(stopping, supervise, drv)
}

// Property 4: If releasing fails, the boot files still go, the disk stays raw
// and usable for a later boot, and the log records why.
func TestReleaseFailureLogsAndKeepsUsable(t *testing.T) {
	plan, dir := instancePlan(t), t.TempDir()

	t.Chdir(dir)

	_, _, err := plan.signedMachine(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	var logged bytes.Buffer

	prev := slog.Default()

	t.Cleanup(func() { slog.SetDefault(prev) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))

	removeBootWith(dir, vmfiles.FixedVHD, func(vmfiles.Shape, string) error { return errFull })
	got, err := contents(filepath.Join(dir, vmfiles.FixedVHD.DiskName(workDisk)))
	_, bootStat := os.Stat(filepath.Join(dir, bootDir))
	_, _, rebootErr := plan.signedMachine(t.Context())

	if !strings.Contains(logged.String(), errFull.Error()) || err != nil ||
		len(got) != grownSize || !errors.Is(bootStat, os.ErrNotExist) || rebootErr != nil {
		t.Fatalf("after failed release: log=%q len=%d err=%v boot=%v reboot=%v",
			logged.String(), len(got), err, bootStat, rebootErr)
	}
}
