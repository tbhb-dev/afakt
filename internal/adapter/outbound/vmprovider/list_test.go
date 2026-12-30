// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Write the private folder records.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const (
	profileOwner  = "one" // localFolder holds this workload until end.
	profilePeer   = "two"
	profileSocket = "private-model-socket"
	profileLog    = "private-model-log"
	profileKey    = "private-control-key"
)

func TestLocalLLMProfile(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		provider, end := localFolder(t)
		defer end()

		provider.Profile = "claude-code:unrelated"
		names := rapid.StringMatching(`claude-code:[a-z][a-z0-9-]{0,62}`)
		want := map[string]string{profileOwner: names.Draw(trial, "name"), profilePeer: ""}

		if rapid.Bool().Draw(trial, "both use models") {
			want[profilePeer] = "claude-code:secondary"
		}

		older, newer := time.Now().Add(-time.Hour), time.Now()
		if rapid.Bool().Draw(trial, "reverse list order") {
			older, newer = newer, older
		}

		writeProfileRecord(trial, provider, profileOwner, want[profileOwner], older)
		writeProfileRecord(trial, provider, profilePeer, want[profilePeer], newer)
		checkLocalProfiles(trial, provider, want, workload.LocalRunning)

		state := workload.LocalLost

		if rapid.Bool().Draw(trial, "main exits before supervisor") {
			path := filepath.Join(provider.Folder(profileOwner), exitedRecord)

			err := os.WriteFile(path, []byte("7"), privateFile)
			if err != nil {
				trial.Fatal(err)
			}

			state = workload.LocalExited
			checkLocalProfiles(trial, provider, want, state)
		}

		end()
		checkLocalProfiles(trial, provider, want, state)
		checkDamagedProfile(trial, provider, want[profilePeer])
	})
}

func writeProfileRecord(
	trial *rapid.T,
	provider Provider,
	workloadID, profile string,
	created time.Time,
) {
	trial.Helper()

	var record boot

	record.Spec.Labels, record.Key = map[string]string{idLabel: workloadID}, []byte(profileKey)
	if profile != "" {
		record.Model = &Model{Profile: profile, Socket: profileSocket, Log: profileLog}
	}

	dir := provider.Folder(workloadID)
	if workloadID == profilePeer {
		err := os.Mkdir(dir, privateDir)
		if err != nil {
			trial.Fatal(err)
		}
	}

	err := errors.Join(
		writeBoot(dir, record),
		os.Chtimes(filepath.Join(dir, "spec"), created, created),
	)
	if err != nil {
		trial.Fatal(err)
	}
}

func checkLocalProfiles(
	trial *rapid.T,
	provider Provider,
	want map[string]string,
	state workload.LocalState,
) {
	trial.Helper()

	found, skipped, err := provider.List()
	if err != nil || len(found) != len(want) || len(skipped) != 0 || found[0].ID == found[1].ID {
		trial.Fatalf("list: %+v, %+v, %v", found, skipped, err)
	}

	for _, item := range found {
		profile, known := want[item.ID]

		wantState := workload.LocalLost
		if item.ID == profileOwner {
			wantState = state
		}

		if !known || item.State != wantState || item.LLMProfile != profile {
			trial.Fatalf("want %s %s %q: listed %+v", item.ID, wantState, profile, item)
		}

		checkProfileRead(trial, provider, item)
	}
}

func checkProfileRead(trial *rapid.T, provider Provider, item workload.Local) {
	trial.Helper()

	view, err := provider.View(item.ID)
	if err != nil || !reflect.DeepEqual(view.Local, item) || len(view.Damaged) != 0 {
		trial.Fatalf("list %+v, view %+v, %v", item, view, err)
	}

	data, err := json.Marshal([]any{item, view})
	if err != nil {
		trial.Fatal(err)
	}

	key := base64.StdEncoding.EncodeToString([]byte(profileKey))
	for _, secret := range []string{provider.Profile, profileSocket, profileLog, key} {
		if strings.Contains(string(data), secret) {
			trial.Fatalf("private data in %s", data)
		}
	}
}

func checkDamagedProfile(trial *rapid.T, provider Provider, peerProfile string) {
	trial.Helper()

	damageProfileRecord(trial, provider.Folder(profileOwner))

	found, skipped, err := provider.List()
	if err != nil || len(found) != 1 || len(skipped) != 1 ||
		skipped[0].Dir != provider.Folder(profileOwner) ||
		[2]string{found[0].ID, found[0].LLMProfile} != [2]string{profilePeer, peerProfile} {
		trial.Fatalf("damaged list: %+v, %+v, %v", found, skipped, err)
	}

	view, err := provider.View(profileOwner)

	if err != nil || view.LLMProfile != "" || len(view.Damaged) == 0 ||
		view.Damaged[0].Record != bootRecord {
		trial.Fatalf("damaged view: %+v, %v", view, err)
	}
}

func damageProfileRecord(trial *rapid.T, dir string) {
	trial.Helper()

	spec := filepath.Join(dir, "spec")

	var err error

	if rapid.Bool().Draw(trial, "spec missing") {
		old := time.Now().Add(-time.Hour)
		err = errors.Join(os.Remove(spec), os.Chtimes(dir, old, old))
	} else {
		err = os.WriteFile(spec, []byte("{"), privateFile)
	}

	if err != nil {
		trial.Fatal(err)
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	provider, end := localFolder(t)
	past := time.Now().Add(-time.Hour)

	var record boot

	record.Spec.ImageRef = "alpine@sha256:abc"
	record.Spec.Labels = map[string]string{idLabel: "older"}
	older, debris := provider.Folder("older"), provider.Folder("debris")
	// "older" lost its supervisor, "starting" is being made and "debris" never was.
	err := errors.Join(
		os.Mkdir(older, privateDir),
		writeBoot(older, record),
		os.Chtimes(filepath.Join(older, "spec"), past, past),
		os.Mkdir(provider.Folder("starting"), privateDir),
		os.Mkdir(debris, privateDir),
		os.Chtimes(debris, past, past),
	)
	if err != nil {
		t.Fatal(err)
	}

	// "one" is running, then its command ends, then its supervisor does. The later
	// listings show that the earlier ones removed nothing.
	for _, step := range []struct {
		want string
		next func()
	}{
		{"one running -", func() {
			path := filepath.Join(provider.Folder("one"), exitedRecord)

			err := os.WriteFile(path, []byte("7"), privateFile)
			if err != nil {
				t.Fatal(err)
			}
		}},
		{"one exited 7", end},
		{"one exited 7", func() {}},
	} {
		found, skipped, err := provider.List()

		got := summarize(found)
		checkView(t, provider, got)

		want := step.want + " ;older lost - alpine;"
		if err != nil || got != want || len(skipped) != 1 || skipped[0].Dir != debris {
			t.Fatalf("list: %q, %+v, %v", got, skipped, err)
		}

		step.next()
	}

	checkOlder(t, provider)
}

// checkOlder views "older" without an exit record. Then it holds it, and gives it
// a record that can't be read.
func checkOlder(t *testing.T, provider Provider) {
	t.Helper()

	view, err := provider.View("older")
	if err != nil || view.State != workload.LocalLost || view.ExitCode != nil {
		t.Fatalf("view without a saved status: %+v, %v", view, err)
	}

	// Only an ended main process leaves an exit record, even a damaged one.
	dir := provider.Folder("older")
	path := filepath.Join(dir, ownerLock)
	createErr := atomicfile.Create(path)

	lock, lockErr := files.TryLock(path, files.Exclusive)
	if lockErr == nil {
		defer func() { _ = lock.Close() }()
	}

	err = errors.Join(createErr, lockErr,
		os.WriteFile(filepath.Join(dir, exitedRecord), []byte("?"), privateFile))
	view, viewErr := provider.View("older")

	err = errors.Join(err, viewErr)
	if err != nil || view.State != workload.LocalExited || len(view.Damaged) != 1 {
		t.Fatalf("damaged exit record: %+v, %v", view, err)
	}

	// A lock that can't be opened, here a link to itself, leaves the state unknown.
	err = errors.Join(os.Remove(path), os.Symlink(path, path))

	view, viewErr = provider.View("older")
	if errors.Join(err, viewErr) != nil || view.State != workload.LocalUnknown {
		t.Fatalf("damaged owner lock: %+v, %v, %v", view, err, viewErr)
	}
}

// summarize writes one part for each workload.
func summarize(found []workload.Local) string {
	var out strings.Builder

	for _, item := range found {
		code := "-"
		if item.ExitCode != nil {
			code = strconv.Itoa(*item.ExitCode)
		}

		fmt.Fprintf(&out, "%s %s %s %s;", item.ID, item.State, code, item.Image)
	}

	return out.String()
}

// checkView holds View to the state that List gives for "one".
func checkView(t *testing.T, provider Provider, listed string) {
	t.Helper()

	view, err := provider.View("one")
	if err != nil || !strings.HasPrefix(listed, summarize([]workload.Local{view.Local})) {
		t.Fatalf("view: %+v, %v", view, err)
	}
}

func TestViewLog(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		logs string
	}{
		{"chosen", ""},
		{"default", t.TempDir()},
	} {
		provider, _ := localFolder(t)
		provider.Logs = test.logs

		view, err := provider.View("one")
		want := provider.supervisorLog(provider.Folder("one"))

		if err != nil || view.Log != want {
			t.Errorf("%s: got %q, %v, want %q", test.name, view.Log, err, want)
		}

		if len(view.Disks) != 1 || view.Disks[0].Name != "workspace" ||
			view.Disks[0].SizeBytes != 4 {
			t.Errorf("%s: disks %+v, want the four-byte workspace", test.name, view.Disks)
		}
	}
}

// Safety: view shows the image's own command only once its record says what it is.
func TestViewImageCommand(t *testing.T) {
	t.Parallel()

	provider, _ := localFolder(t)
	dir := provider.Folder("one")

	record, err := readBoot(dir)

	record.Spec.ImageCommand = true

	err = errors.Join(err, writeBoot(dir, record))
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		settings string // Empty for no file.
		command  []string
		damaged  int
	}{
		{"", nil, 0},
		{"{", nil, 1},
		{`{}`, nil, 0},
		{`{"entrypoint":["/app"],"cmd":["serve"]}`, []string{"/app", "serve"}, 0},
	} {
		if test.settings != "" {
			path := filepath.Join(dir, imageSettings)
			err = os.WriteFile(path, []byte(test.settings), privateFile)
		}

		view, viewErr := provider.View("one")
		if errors.Join(err, viewErr) != nil || !slices.Equal(view.Command, test.command) ||
			(view.HasCommand != nil) != (test.command != nil) || len(view.Damaged) != test.damaged {
			t.Errorf("%q: %+v, %v, %v", test.settings, view, err, viewErr)
		}
	}
}

// managedProvider has a folder of its own for workloads from the server.
func managedProvider(t *testing.T) Provider {
	t.Helper()

	var provider Provider

	provider.State, provider.Managed = t.TempDir(), true

	return provider
}

func aStart() ManagedStart {
	return ManagedStart{Start: aStartID, Reservation: 2, Attempt: 1}
}

// startOfWorkload is the record of the start of the workload with this ID.
func startOfWorkload(workloadID string) intent {
	record := intentOf(anIntent())
	record.Workload = workloadID

	return record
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
		writeRecord(provider.records, dir, startRecord, startOfWorkload(workloadID)),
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

const aStartID = "workload_start_01kc000000e008000000000001"

// damagedRecords are records whose content isn't evidence.
func damagedRecords() map[string][2]string {
	return map[string][2]string{
		"a half-written start": {startRecord, `{"start":"workload_st`},
		"two starts in one record": {
			startRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":1,"attempt":1,"workload":"one"}{}`,
		},
		"an unknown field": {
			startRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":1,"attempt":1,"workload":"one","old":1}`,
		},
		"no reservation": {
			startRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":0,"attempt":1,"workload":"one"}`,
		},
		"a start without a workload": {
			startRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1}`,
		},
		"a damaged boot record": {bootRecord, "?"},
		"a local workload's boot record": {
			bootRecord, `{"Spec":{"Labels":{"afakt.workload":"one"}}}`,
		},
		"another workload's boot record": {
			bootRecord, `{"Spec":{"Labels":{"afakt.workload":"two"}},"managed":true}`,
		},
		"the answer about another start": {
			answerRecord,
			`{"start":"workload_start_01kc000000e008000000000002","reservation":1,"attempt":1,"answer":"ended"}`,
		},
		"an empty answer": {answerRecord, ""},
		"a start ID of another form": {
			startRecord,
			`{"start":"workload_start_1","reservation":2,"attempt":1,"workload":"one"}`,
		},
		"a reservation too high for the server": {
			startRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":9007199254740992,"attempt":1,"workload":"one"}`,
		},
		"a marker of another attempt": {
			markerRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":2,"boot":"a"}`,
		},
		"a marker without a boot": {
			markerRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1}`,
		},
		"a start time without a marker": {
			startedRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1,"boot":"a",` +
				`"at":"2026-12-29T00:00:00Z"}`,
		},
		"an exit without a start": {
			finishedRecord,
			`{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1,"boot":"a",` +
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
		"a marker without a boot record": func(t *testing.T, dir string) {
			t.Helper()
			remove(t, dir, bootRecord)
			write(
				t,
				dir,
				markerRecord,
				`{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1,"boot":"a"}`,
			)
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

// unclaimed is a folder that has nothing but the intent to claim its start.
func unclaimed(folder worker.Folder) worker.Folder {
	folder.Unclaimed = true

	return folder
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
	record := `{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1,"answer":"ended"}`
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
		making: unclaimed(want(making, "making", true, false, "")),
		lost:   want(lost, "lost", false, true, ""),
		done:   want(done, "done", false, true, worker.EndedAnswer),
	}
	if len(found.Unread) != 0 || !maps.Equal(got, expected) {
		t.Errorf("starts %+v, unread %v", got, found.Unread)
	}
}

// Safety: an exit of another boot, a status that no process can have, and a
// marker before the boot record are no evidence.
func TestContradictingRecords(t *testing.T) {
	t.Parallel()

	const (
		start  = `{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1,`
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
		"an exit of nothing": {finishedRecord, start + `"boot":"a",` + moment, 1},
		"a lost exit":        {finishedRecord, start + `"boot":"a","lost":true,` + moment, 0},
		"a lost exit status": {finishedRecord, start + `"boot":"a","lost":true,"code":0,` + moment, 1},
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
