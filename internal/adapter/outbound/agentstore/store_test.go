// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentstore_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/agentstore"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
)

func sampleLaunch(runID string, created time.Time) agentrun.Launch {
	return agentrun.Launch{
		SchemaVersion: agentrun.SchemaVersion, ID: runID, Repo: "/repo", Image: "img",
		Profile: "prof", Model: "m", Effort: "high", Checks: []string{"true"},
		TimeoutSeconds: 60, SourceCommit: "src", BaseCommit: "base", CreatedAt: created,
	}
}

func sampleResult(runID string, tag int) agentrun.Result {
	code := tag

	return agentrun.Result{
		SchemaVersion: agentrun.SchemaVersion, ID: runID, Outcome: agentrun.Failed,
		Reason: fmt.Sprintf("r-%d", tag), ExitCode: &code, Summary: fmt.Sprintf("s-%d", tag),
		SessionID: "", Usage: nil, Checks: nil, Tree: "", PatchVerified: false,
		FinishedAt: time.Date(2026, 12, 25, 12, 0, tag%60, 0, time.UTC),
	}
}

func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Errorf("stat %s: %v", path, err)
	} else if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %v; want %v", path, got, want)
	}
}

func checkWholeOnce(t *testing.T, store *agentstore.Store, runID string) {
	t.Helper()

	launch, err := store.Launch(runID)
	samePair := strings.TrimPrefix(launch.Model, "m-") == strings.TrimPrefix(launch.Profile, "p-")
	initial := launch.Model == "m" && launch.Profile == "prof"

	if err != nil || (!initial && !samePair) {
		t.Errorf("torn launch %+v, err=%v", launch, err)
	}

	result, err := store.Result(runID)
	sameRes := strings.TrimPrefix(result.Reason, "r-") == strings.TrimPrefix(result.Summary, "s-")

	if err != nil && !errors.Is(err, agentrun.ErrNotFound) {
		t.Errorf("result read error: %v", err)
	} else if err == nil && !sameRes {
		t.Errorf("torn result %+v", result)
	}
}

func TestStorePrivate(t *testing.T) {
	t.Parallel()

	root, runID := filepath.Join(t.TempDir(), "agent"), "run1"
	runDir := filepath.Join(root, runID)

	err := errors.Join(
		os.MkdirAll(runDir, 0o755), //nolint:gosec // Open fixture to verify closing.
		os.Chmod(root, 0o755),      //nolint:gosec // Defeat umask for open fixture.
		os.Chmod(runDir, 0o755),    //nolint:gosec // Defeat umask for open fixture.
	)
	if err != nil {
		t.Fatal(err)
	}

	store := agentstore.New(root)

	err = errors.Join(
		store.SaveLaunch(sampleLaunch(runID, time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC))),
		store.SaveResult(sampleResult(runID, 1)),
		store.SaveFile(runID, "change.patch", []byte("d")),
		store.SaveFile(runID, "draft.md", []byte("d")),
		store.SaveFile(runID, "checks.log", []byte("l")),
		store.AppendTranscript(runID, []byte("line\n")),
	)
	if err != nil {
		t.Fatal(err)
	}

	checkMode(t, root, 0o700)
	checkMode(t, runDir, 0o700)

	for _, name := range []string{
		"launch.json", "result.json", "change.patch", "draft.md", "checks.log", "transcript.jsonl", "lock",
	} {
		checkMode(t, filepath.Join(runDir, name), 0o600)
	}
}

func TestStoreWhole(t *testing.T) {
	t.Parallel()

	store, runID := agentstore.New(t.TempDir()), "run1"
	base := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	err := store.SaveLaunch(sampleLaunch(runID, base))
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})

	var group sync.WaitGroup
	group.Go(func() {
		defer close(done)

		for idx := range 80 {
			launch := sampleLaunch(runID, base.Add(time.Duration(idx)*time.Second))
			launch.Model, launch.Profile = fmt.Sprintf("m-%d", idx), fmt.Sprintf("p-%d", idx)

			writeErr := errors.Join(
				store.SaveLaunch(launch),
				store.SaveResult(sampleResult(runID, idx)),
			)
			if writeErr != nil {
				t.Errorf("write %d: %v", idx, writeErr)
			}
		}
	})

	for {
		checkWholeOnce(t, store, runID)

		select {
		case <-done:
			group.Wait()

			return
		default:
		}
	}
}

func seedLaunchesAndDamage(t *testing.T, root string, store *agentstore.Store) {
	t.Helper()

	first := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	second := time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC)

	for _, launch := range []agentrun.Launch{
		sampleLaunch("b", second), sampleLaunch("c", first), sampleLaunch("a", second),
	} {
		err := store.SaveLaunch(launch)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := os.Rename(filepath.Join(root, "b"), filepath.Join(root, "misplaced"))
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(
		store.SaveLaunch(sampleLaunch("b", second)),
		os.WriteFile(filepath.Join(root, "stray"), []byte("x"), 0o600),
		os.Mkdir(filepath.Join(root, "bad-id"), 0o700),
		os.Mkdir(filepath.Join(root, "corrupt"), 0o700),
		os.WriteFile(filepath.Join(root, "corrupt", "launch.json"), []byte("{"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}
}

func checkMissingID(t *testing.T, root string, store *agentstore.Store) {
	t.Helper()

	_, launchErr := store.Launch("missing")
	_, resultErr := store.Result("missing")

	for _, callErr := range []error{
		launchErr, resultErr, store.SaveResult(sampleResult("missing", 1)),
		store.SaveFile("missing", "draft.md", []byte("x")),
	} {
		if !errors.Is(callErr, agentrun.ErrNotFound) {
			t.Errorf("missing ID returned %v; want ErrNotFound", callErr)
		}
	}

	_, err := os.Stat(filepath.Join(root, "missing"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unknown ID created folder: %v", err)
	}
}

//nolint:paralleltest // Replaces the default slog logger to assert warnings.
func TestStoreLaunchesAndMissing(t *testing.T) {
	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	t.Cleanup(func() { slog.SetDefault(previous) })

	root := t.TempDir()
	store := agentstore.New(root)

	got, err := store.Launches()
	if err != nil || len(got) != 0 {
		t.Fatalf("empty Launches = %v, %v", got, err)
	}

	seedLaunchesAndDamage(t, root, store)

	_, err = store.Launch("misplaced")
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("misplaced launch returned %v, want invalid data", err)
	}

	got, err = store.Launches()
	if err != nil {
		t.Fatal(err)
	}

	ids := make([]string, len(got))
	for idx, launch := range got {
		ids[idx] = launch.ID
	}

	if !slices.Equal(ids, []string{"a", "b", "c"}) ||
		!strings.Contains(logs.String(), "bad-id") || !strings.Contains(logs.String(), "corrupt") ||
		!strings.Contains(logs.String(), "misplaced") {
		t.Errorf("Launches ids=%v, logs=%q", ids, logs.String())
	}

	checkMissingID(t, root, store)
}

func badInputs() (*rapid.Generator[string], *rapid.Generator[string]) {
	badIDs := []string{
		"", ".", "..", "../outside", "a/b", `a\b`, "a\x00b", strings.Repeat("a", 65),
	}
	badFiles := []string{
		"", "../launch.json", "launch.json", "result.json", "transcript.jsonl", "lock",
	}

	badID := rapid.OneOf(rapid.SampledFrom(badIDs),
		rapid.String().Filter(func(cand string) bool { return agentrun.CheckID(cand) != nil }))
	badFile := rapid.OneOf(rapid.SampledFrom(badFiles),
		rapid.String().Filter(func(name string) bool {
			return name != "change.patch" && name != "draft.md" && name != "checks.log"
		}))

	return badID, badFile
}

func TestStoreConfined(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	root, outside := filepath.Join(base, "store"), filepath.Join(base, "outside")
	sentinel := filepath.Join(outside, "keep")

	err := errors.Join(os.MkdirAll(outside, 0o700), os.WriteFile(sentinel, []byte("ok"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	store := agentstore.New(root)

	err = store.SaveLaunch(sampleLaunch("ok1", time.Now().UTC()))
	if err != nil {
		t.Fatal(err)
	}

	badID, badFile := badInputs()

	rapid.Check(t, func(run *rapid.T) {
		runID := badID.Draw(run, "id")
		_, launchErr := store.Launch(runID)
		_, resultErr := store.Result(runID)
		_, sizeErr := store.TranscriptSize(runID)
		_, openErr := readTranscript(store, runID, 0)
		release, lockErr := store.Lock(t.Context(), runID)
		if release != nil {
			_ = release()
		}

		for _, callErr := range []error{
			store.SaveLaunch(sampleLaunch(runID, time.Now().UTC())), launchErr, resultErr,
			store.SaveResult(sampleResult(runID, 0)), store.SaveFile(runID, "draft.md", []byte("x")),
			store.AppendTranscript(runID, nil), sizeErr, openErr, lockErr,
		} {
			if !errors.Is(callErr, agentrun.ErrInvalidID) {
				run.Fatalf("id %q: got %v, want ErrInvalidID", runID, callErr)
			}
		}

		name := badFile.Draw(run, "file")
		if store.SaveFile("ok1", name, []byte("x")) == nil {
			run.Fatalf("SaveFile accepted %q", name)
		}
	})

	data, err := os.ReadFile(sentinel) //nolint:gosec // Test fixture path.
	if err != nil || string(data) != "ok" {
		t.Errorf("sentinel changed: %q, %v", data, err)
	}
}
