// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These boot a workload's machine, up to where the hypervisor would take it, with
// the shape of files that HCS takes. CI's Windows job picks them by their name.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/vmfiles"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files/filestest"
)

const (
	templateSize = 8 << 10
	grownSize    = 16 << 10
	standInName  = "kernel"
	// sizedArguments is what a guest is told about its three writable disks.
	sizedArguments = " afakt.scratch=%d afakt.scratch.blank=1 afakt.work=%d afakt.home=%d "
)

// instancePlan is a plan with stand-ins for the images, which every workload shares.
func instancePlan(t *testing.T) boot {
	t.Helper()

	var plan boot

	plan.Assets, plan.Templates = t.TempDir(), t.TempDir()
	plan.Image.Disk = filepath.Join(t.TempDir(), "image.erofs")
	plan.files = vmfiles.FixedVHD
	plan.Spec.Labels = map[string]string{idLabel: "workload_01made0up"}
	plan.Spec.Resources.Disks = workloads.DiskSizes{
		Workspace: grownSize, Home: grownSize, Scratch: grownSize,
	}

	newWorkspace := filepath.Join(plan.Templates, workspaceDisk) + newMark
	newHome := filepath.Join(plan.Templates, homeDiskFile) + newMark

	for path, data := range map[string][]byte{
		filepath.Join(plan.Assets, standInName): []byte(standInName),
		filepath.Join(plan.Assets, "initrd"):    []byte("initrd"),
		filepath.Join(plan.Assets, baseDisk):    bytes.Repeat([]byte("b"), templateSize),
		plan.Image.Disk:                         bytes.Repeat([]byte("i"), templateSize),
		newWorkspace:                            nil,
		newHome:                                 nil,
	} {
		err := os.WriteFile(path, data, privateFile)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := errors.Join(
		writeSparse(filepath.Join(plan.Templates, scratchDisk), templateSize, true),
		writeSparse(filepath.Join(plan.Templates, workspaceDisk), templateSize, true),
		writeSparse(filepath.Join(plan.Templates, homeDiskFile), templateSize, true),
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
	// data and home are what the workspace and home disks have to hold.
	data []byte
	home []byte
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

	checkVHDBody(draw, scratchDisk, disks[scratchDisk], make([]byte, grownSize))
	checkVHDBody(draw, workDisk, disks[workDisk], w.data)
	checkVHDBody(draw, homeDisk, disks[homeDisk], w.home)
	w.checkCommandLine(draw)
}

func checkVHDBody(draw *rapid.T, name, path string, want []byte) {
	got, err := contents(path)
	if err != nil || len(got) != grownSize+512 || !bytes.Equal(got[:grownSize], want) {
		draw.Fatalf("%s disk has %d bytes or wrong data: %v", name, len(got), err)
	}
}

func (w *keptWorkload) checkCommandLine(draw *rapid.T) {
	// The guest is told sizes without the footer, and formats only blank disks.
	var blank []string

	zeros := make([]byte, grownSize)
	if bytes.Equal(w.data, zeros) {
		blank = append(blank, workDisk)
	}

	if bytes.Equal(w.home, zeros) {
		blank = append(blank, homeDisk)
	}

	sizes := fmt.Sprintf(sizedArguments, grownSize, grownSize, grownSize)
	wantSuffix := firstBootScript(blank)
	badSuffix := wantSuffix == "" && strings.Contains(w.spec.CommandLine, "rdinit=") ||
		wantSuffix != "" && !strings.HasSuffix(w.spec.CommandLine, wantSuffix)

	if !strings.Contains(w.spec.CommandLine, sizes) || badSuffix {
		draw.Fatalf("blank %v: %q", blank, w.spec.CommandLine)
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
	copy(w.home[offset:], part)
}

// end is the VM's end: its copies go, and the workspace and home disks stay, raw.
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

	if err != nil || !slices.Equal(names, []string{"home.vhd", "work.vhd"}) {
		draw.Fatalf("after the VM: %v, %v", names, err)
	}

	for name, want := range map[string][]byte{"work.vhd": w.data, "home.vhd": w.home} {
		checkRawDisk(draw, filepath.Join(w.dir, name), want)
	}
}

func checkRawDisk(draw *rapid.T, path string, want []byte) {
	got, gotErr := contents(path)
	info, statErr := os.Stat(path)

	// The supervisor's end releases nothing, so no stop waits for a scan.
	if gotErr != nil || statErr != nil || info == nil || filestest.IsSparse(info) ||
		!bytes.Equal(got, want) {
		draw.Fatalf("after the VM %s: %d bytes, %v, %v", path, len(got), gotErr, statErr)
	}
}

// crash ends the VM with its supervisor, so nothing is cleaned up.
func (w *keptWorkload) crash(*rapid.T) { w.booted = false }

// Safety: the workspace and home disks keep their data from instance to instance,
// also after a crash that left their footers, and new ones are still formatted.
// Liveness: once the VM is gone, only those disks are left.
func TestInstanceFilesKeepTheWorkspace(t *testing.T) {
	plan := instancePlan(t)

	rapid.Check(t, func(draw *rapid.T) {
		var workload keptWorkload

		workload.plan, workload.dir = plan, t.TempDir()
		workload.data, workload.home = make([]byte, grownSize), make([]byte, grownSize)
		t.Chdir(workload.dir)
		workload.boot(draw)

		draw.Repeat(map[string]func(*rapid.T){
			"boot": workload.boot, "write": workload.write,
			"end": workload.end, "crash": workload.crash,
		})
	})
}

// Safety: a disk is released only once the supervisor's process has ended, also
// after a failed start, and a stop succeeds however long that takes.
func TestCleanReleasesOnlyOnceGone(t *testing.T) {
	t.Parallel()

	provider, claimed := claimedInstance(t, time.Time{})
	began, finish, cleaned := make(chan string, 2), make(chan error), make(chan error, 1)
	running := true
	provider.release = func(_ context.Context, path string) error {
		if running {
			return errFull
		}

		began <- path

		return <-finish
	}
	boots := launches{count: 0, failure: errFull}
	failed := provider.bootOnce(t.Context(), claimed, 1, free, boots.launch)
	instance := onlyInstance(t, provider)

	// The process that the folder names, here this one, still runs.
	var record boot

	record.Key = make([]byte, control.KeySize)
	err := errors.Join(
		writeBoot(instance.Dir, record),
		recordProcess(instance.Dir, os.Getpid()),
	)
	early := provider.Clean(t.Context(), instance.Dir)

	if !errors.Is(failed, errFull) || !errors.Is(early, errNotGone) || err != nil {
		t.Fatalf("while the process runs: %v, %v, %v", failed, early, err)
	}

	running, err = false, os.Remove(filepath.Join(instance.Dir, processRecord))

	go func() { cleaned <- provider.Clean(t.Context(), instance.Dir) }()

	workPath := <-began
	err = errors.Join(err, provider.Stop(t.Context(), instance, 1, 0))

	finish <- errFull

	homePath := <-began

	finish <- nil

	result := <-cleaned
	wantPaths := []string{
		filepath.Join(instance.Dir, vmfiles.Host().DiskName(workDisk)),
		filepath.Join(instance.Dir, vmfiles.Host().DiskName(homeDisk)),
	}

	if !errors.Is(result, errFull) || err != nil ||
		!slices.Equal([]string{workPath, homePath}, wantPaths) ||
		!instance.Gone || instance.Waits() {
		t.Fatalf("clean %v, stop %v, paths %s %s, %+v", result, err, workPath, homePath, instance)
	}
}
