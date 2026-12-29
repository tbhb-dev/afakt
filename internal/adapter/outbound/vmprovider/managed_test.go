// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Writes the private folder records.

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// managedProvider has a folder of its own for workloads from the server.
func managedProvider(t *testing.T) Provider {
	t.Helper()

	var provider Provider

	provider.State, provider.Managed = t.TempDir(), true

	return provider
}

func aStart() ManagedStart {
	return ManagedStart{Start: "workload_start_1", Reservation: 2, Attempt: 1}
}

// managedFolder writes the records of a start of the workload with this ID before
// any boot, and returns the folder. Nobody holds its lock.
func managedFolder(t *testing.T, provider Provider, workloadID string) string {
	t.Helper()

	var record boot

	record.Managed = true
	record.Spec.Labels = map[string]string{idLabel: workloadID}
	dir := provider.Folder(workloadID)

	err := errors.Join(
		os.Mkdir(dir, privateDir),
		atomicfile.Create(filepath.Join(dir, ownerLock)),
		writeRecord(provider.records, dir, startRecord, aStart()),
		writeBoot(dir, record),
	)
	if err != nil {
		t.Fatal(err)
	}

	return dir
}

// hold takes the place of a supervisor of dir until the test ends, or release runs.
func hold(t *testing.T, dir string) func() {
	t.Helper()

	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Exclusive)
	if err != nil {
		t.Fatal(err)
	}

	release := func() { _ = lock.Unlock() }
	t.Cleanup(release)

	return release
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()

	err := os.WriteFile(filepath.Join(dir, name), []byte(data), privateFile)
	if err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, dir, name string) {
	t.Helper()

	err := os.Remove(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
}

func age(t *testing.T, dir string) {
	t.Helper()

	old := time.Now().Add(-time.Minute)

	err := os.Chtimes(dir, old, old)
	if err != nil {
		t.Fatal(err)
	}
}

// damagedRecords are records whose content isn't evidence.
func damagedRecords() map[string][2]string {
	return map[string][2]string{
		"a half-written start":     {startRecord, `{"start":"workload_st`},
		"two starts in one record": {startRecord, `{"start":"a","reservation":1,"attempt":1}{}`},
		"an unknown field":         {startRecord, `{"start":"a","reservation":1,"old":1}`},
		"no reservation":           {startRecord, `{"start":"a","reservation":0,"attempt":1}`},
		"a damaged boot record":    {bootRecord, "?"},
		"a local workload's boot record": {
			bootRecord, `{"Spec":{"Labels":{"afakt.workload":"one"}}}`,
		},
		"another workload's boot record": {
			bootRecord, `{"Spec":{"Labels":{"afakt.workload":"two"}},"managed":true}`,
		},
		"the answer about another start": {
			answerRecord, `{"start":"b","reservation":1,"attempt":1,"answer":"ended"}`,
		},
		"an empty answer": {answerRecord, ""},
		"a marker of another attempt": {
			markerRecord,
			`{"start":"workload_start_1","reservation":2,"attempt":2,"boot":"a"}`,
		},
		"a marker without a boot": {
			markerRecord, `{"start":"workload_start_1","reservation":2,"attempt":1}`,
		},
		"a start time without a marker": {
			startedRecord, `{"start":"workload_start_1","reservation":2,"attempt":1,"boot":"a",` +
				`"at":"2026-12-29T00:00:00Z"}`,
		},
		"an exit without a start": {
			finishedRecord, `{"start":"workload_start_1","reservation":2,"attempt":1,"boot":"a",` +
				`"code":3,"at":"2026-12-29T00:00:00Z"}`,
		},
	}
}

// damaged are the ways in which a folder or its records aren't evidence.
func damaged() map[string]func(*testing.T, string) {
	ways := map[string]func(*testing.T, string){
		"no record of its start": func(t *testing.T, dir string) {
			t.Helper()
			remove(t, dir, startRecord)
			age(t, dir)
		},
		"a record that's a folder": func(t *testing.T, dir string) {
			t.Helper()
			remove(t, dir, startRecord)

			err := os.Mkdir(filepath.Join(dir, startRecord), privateDir)
			if err != nil {
				t.Fatal(err)
			}
		},
		"no lock": func(t *testing.T, dir string) {
			t.Helper()
			remove(t, dir, ownerLock)
		},
		"no boot record": func(t *testing.T, dir string) {
			t.Helper()
			remove(t, dir, bootRecord)
		},
		"a folder that nobody can read": func(t *testing.T, dir string) {
			t.Helper()

			if os.Geteuid() == 0 {
				t.Skip("root can read anything")
			}

			chmod(t, dir, 0)
			t.Cleanup(func() { chmod(t, dir, privateDir) })
		},
	}

	for name, record := range damagedRecords() {
		ways[name] = func(t *testing.T, dir string) {
			t.Helper()
			write(t, dir, record[0], record[1])
		}
	}

	return ways
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()

	err := os.Chmod(path, mode)
	if err != nil {
		t.Error(err)
	}
}

// A link in place of a folder shows too.
func TestLinkedFolder(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	link := filepath.Join(provider.State, "link")

	err := os.Symlink(t.TempDir(), link)
	if err != nil {
		t.Fatal(err)
	}

	found := provider.Starts(t.Context())
	if len(found.Unread) != 1 || !errors.Is(found.Unread[0], errNotAFolder) {
		t.Errorf("starts %+v, unread %v", found.Starts, found.Unread)
	}
}

// Safety: a folder or a record that's no evidence shows with its path, and never
// leads to a list that counts as complete. The others are still listed.
func TestDamagedFolders(t *testing.T) {
	t.Parallel()

	for name, damage := range damaged() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider := managedProvider(t)
			dir := managedFolder(t, provider, profileOwner)
			managedFolder(t, provider, "good")
			damage(t, dir)

			found := provider.Starts(t.Context())
			if len(found.Unread) != 1 || !strings.Contains(found.Unread[0].Error(), dir) ||
				len(found.Starts) != 1 {
				t.Errorf("starts %+v, unread %v", found.Starts, found.Unread)
			}
		})
	}
}

func TestUnreadableFolderOfWorkloads(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	provider.State = filepath.Join(provider.State, "file")

	found := provider.Starts(t.Context())
	if len(found.Unread) != 0 {
		t.Errorf("without the folder: %v", found.Unread)
	}

	err := os.WriteFile(provider.State, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	found = provider.Starts(t.Context())
	if len(found.Unread) != 1 {
		t.Errorf("with a file in its place: %v", found.Unread)
	}
}

// Folders of all kinds stand beside each other: one that's being made and a log
// say nothing, a running one and a dead one are listed.
func TestStarts(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	held := managedFolder(t, provider, "held")
	hold(t, held)

	making := managedFolder(t, provider, "making")
	remove(t, making, "spec")
	hold(t, making)

	lost := managedFolder(t, provider, "lost")
	write(t, lost, ".new-half", `{"sta`) // A write that a crash cut off.
	done := managedFolder(t, provider, "done")
	record := `{"start":"workload_start_1","reservation":2,"attempt":1,"answer":"ended"}`
	write(t, done, answerRecord, record)
	write(t, provider.State, "one.failed.log", "")

	err := os.Mkdir(provider.Folder("young"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	found := provider.Starts(t.Context())
	got := map[string]worker.Folder{}

	for _, start := range found.Starts {
		got[start.Dir] = start
	}

	want := func(dir, workloadID string, isHeld, gone bool, answer string) worker.Folder {
		var folder worker.Folder

		folder.Dir, folder.WorkloadID, folder.StartID = dir, workloadID, aStart().Start
		folder.Reservation, folder.Held, folder.Gone, folder.Answer = 2, isHeld, gone, answer

		return folder
	}

	expected := map[string]worker.Folder{
		held:   want(held, "held", true, false, ""),
		making: want(making, "", true, false, ""),
		lost:   want(lost, "lost", false, true, ""),
		done:   want(done, "done", false, true, worker.EndedAnswer),
	}
	if len(found.Unread) != 0 || !maps.Equal(got, expected) {
		t.Errorf("starts %+v, unread %v", got, found.Unread)
	}
}

// Safety: a virtual machine counts as gone only once nobody holds the lock, its
// supervisor's process has ended and its boot files are deleted.
func TestGone(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	boot := filepath.Join(dir, bootDir)

	err := os.MkdirAll(filepath.Join(boot, "run"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	isGone := func() bool { return onlyStart(t, provider).Gone }

	release := hold(t, dir)

	err = provider.Clean(dir)
	_, stat := os.Stat(boot)

	if !errors.Is(err, files.ErrLocked) || stat != nil || isGone() {
		t.Fatalf("under a supervisor: %v, %v", err, stat)
	}

	release()

	if isGone() {
		t.Fatal("gone with its boot files still there")
	}

	err = provider.Clean(dir)
	if err != nil || !isGone() {
		t.Fatalf("after the cleanup: %v", err)
	}
}

// onlyStart returns the one start of a provider whose folders are all evidence.
func onlyStart(t *testing.T, provider Provider) worker.Folder {
	t.Helper()

	found := provider.Starts(t.Context())
	if len(found.Unread) != 0 || len(found.Starts) != 1 {
		t.Fatalf("starts %+v, unread %v", found.Starts, found.Unread)
	}

	return found.Starts[0]
}

// A folder whose supervisor's process still runs isn't gone, and a record of the
// process that a crash damaged doesn't keep it for good.
func TestGoneProcess(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	isGone := func() bool { return onlyStart(t, provider).Gone }

	err := recordProcess(dir, os.Getpid()) // A process that still runs.
	if err != nil || isGone() {
		t.Fatalf("with its supervisor's process: %v", err)
	}

	for _, ended := range []string{"", "?", "999999999 1 boot", "1 1 boot"} {
		write(t, dir, processRecord, ended)

		if !isGone() {
			t.Errorf("not gone with the process record %q", ended)
		}
	}
}

// Safety: the server's last word goes only into the folder of its start.
func TestAnswered(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	managedFolder(t, provider, profileOwner)

	start := provider.Starts(t.Context()).Starts[0]
	other := start
	other.Reservation++

	var nowhere worker.Folder

	nowhere.Dir = provider.State
	wrong := provider.Answered(other, worker.EndedAnswer)
	missing := provider.Answered(nowhere, worker.EndedAnswer)
	before := provider.Starts(t.Context()).Starts[0].Answer

	err := provider.Answered(start, worker.EndedAnswer)
	after := provider.Starts(t.Context()).Starts[0].Answer

	if !errors.Is(wrong, errOtherStart) || !errors.Is(missing, errOtherStart) || before != "" ||
		err != nil || after != worker.EndedAnswer {
		t.Errorf("%v, %v, %q, then %v, %q", wrong, missing, before, err, after)
	}
}

// A launch has a start exactly if it's for the workloads from the server.
func TestLaunchKind(t *testing.T) {
	t.Parallel()

	var (
		spec   workload.WorkloadSpec
		local  Provider
		nobody ManagedStart
	)

	managed := managedProvider(t)
	local.State = t.TempDir()

	_, launched := managed.Launch(t.Context(), spec)
	_, started := local.RunStart(t.Context(), spec, aStart())
	_, unnamed := managed.RunStart(t.Context(), spec, nobody)
	left, err := os.ReadDir(managed.State)

	if !errors.Is(launched, errStartKind) || !errors.Is(started, errStartKind) ||
		!errors.Is(unnamed, errStartKind) || err != nil || len(left) != 0 {
		t.Errorf("%v, %v, %v, left %v: %v", launched, started, unnamed, left, err)
	}
}

// Safety: what works on local workloads refuses a folder of one from the server,
// and leaves its files.
func TestLocalRefusesContradiction(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	before := contents(t, dir)
	provider.Managed = false

	_, lost := provider.Lost(profileOwner)
	discarded := provider.DiscardLost(profileOwner)
	found, skipped, listed := provider.List()

	provider.Managed = true
	mine := provider.DiscardLost(profileOwner)

	if !errors.Is(lost, errKind) || !errors.Is(discarded, errKind) || listed != nil ||
		len(found) != 0 || len(skipped) != 1 || !errors.Is(mine, workload.ErrManaged) ||
		!maps.Equal(contents(t, dir), before) {
		t.Errorf("%v, %v, %v, %v, %v, %v", lost, discarded, found, skipped, listed, mine)
	}
}

// managedStandIn launches with a supervisor that runs script, into the folders
// of the workloads from the server.
func managedStandIn(t *testing.T, script string) (Provider, workload.WorkloadSpec) {
	t.Helper()

	provider := standInProvider(t, newFixtureRegistry(t), script)
	provider.Managed, provider.Logs = true, filepath.Join(t.TempDir(), "logs")

	var spec workload.WorkloadSpec

	spec.ImageRef, spec.Labels = fixtureImage, map[string]string{idLabel: profileOwner}
	spec.Command = []string{"make"}

	return provider, spec
}

// Safety: a workload from the server has its start on record from the launch on,
// and neither the end of its supervisor nor a kill deletes its files.
func TestRunStartKeepsFiles(t *testing.T) {
	t.Parallel()

	for name, script := range map[string]string{
		"a supervisor that ends":  "touch work",
		"a supervisor that fails": "touch work; exit 1",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, spec := managedStandIn(t, script)

			attached, err := provider.RunStart(t.Context(), spec, aStart())
			if err == nil {
				err = errors.Join(attached.Remove(t.Context()), attached.Close())
			}

			_, workErr := os.Stat(filepath.Join(provider.Folder(profileOwner), workDisk))
			start := onlyStart(t, provider)

			if workErr != nil || start.StartID != aStart().Start ||
				start.WorkloadID != profileOwner ||
				!start.Gone ||
				start.Marker {
				t.Errorf("launch: %v, files: %v, start: %+v", err, workErr, start)
			}
		})
	}
}

// Safety: without its record on the disk, nothing boots, and no folder stays.
func TestRunStartWithoutRecord(t *testing.T) {
	t.Parallel()

	ways := map[string]func(*testing.T, *Provider){
		"a file in place of the logs": func(t *testing.T, p *Provider) {
			t.Helper()
			write(t, filepath.Dir(p.Logs), filepath.Base(p.Logs), "")
		},
	}
	for _, step := range steps() {
		ways["no "+string(step)] = func(_ *testing.T, p *Provider) {
			disk := &faulty{record: startRecord, step: step, broken: true}
			p.records = disk.writer()
		}
	}

	for name, broken := range ways {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, spec := managedStandIn(t, "touch booted")
			broken(t, &provider)

			_, err := provider.RunStart(t.Context(), spec, aStart())
			left, readErr := os.ReadDir(provider.State)

			if err == nil || readErr != nil || len(left) != 0 {
				t.Errorf("launch: %v, left: %v, %v", err, left, readErr)
			}
		})
	}
}

// Safety: an exit of another boot, a status that no process can have, and a
// marker before the boot record are no evidence.
func TestContradictingRecords(t *testing.T) {
	t.Parallel()

	const (
		start  = `{"start":"workload_start_1","reservation":2,"attempt":1,`
		moment = `"at":"2026-12-29T00:00:00Z"}`
	)

	good := map[string]string{
		markerRecord:   start + `"boot":"a"}`,
		startedRecord:  start + `"boot":"a",` + moment,
		finishedRecord: start + `"boot":"a","code":3,` + moment,
	}

	for name, test := range map[string]struct {
		record, data string
		want         int // Records that are no evidence.
	}{
		"all good":           {markerRecord, good[markerRecord], 0},
		"another boot":       {finishedRecord, start + `"boot":"b","code":3,` + moment, 1},
		"an impossible code": {finishedRecord, start + `"boot":"a","code":256,` + moment, 1},
		"an exit of no time": {finishedRecord, start + `"boot":"a","code":3}`, 1},
		"a start of no time": {startedRecord, start + `"boot":"a"}`, 1},
		"a start of another": {startedRecord, start + `"boot":"b",` + moment, 1},
		"no boot record":     {bootRecord, "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider := managedProvider(t)
			dir := managedFolder(t, provider, profileOwner)

			for record, data := range good {
				write(t, dir, record, data)
			}

			if test.record == bootRecord {
				remove(t, dir, bootRecord)
				hold(t, dir)
			} else {
				write(t, dir, test.record, test.data)
			}

			found := provider.Starts(t.Context())
			if len(found.Unread) != test.want || len(found.Starts) != 1-test.want {
				t.Errorf("starts %+v, unread %v", found.Starts, found.Unread)
			}
		})
	}
}
