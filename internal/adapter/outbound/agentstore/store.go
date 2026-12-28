// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentstore keeps records of local agent runs in private folders on the host.
package agentstore

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const (
	launchName     = "launch.json"
	resultName     = "result.json"
	lockName       = "lock"
	transcriptName = "transcript.jsonl"
	transcriptMode = 0o600
)

var errInvalidFile = errors.New("file name isn't allowed in an agent run record")

// Store keeps one private folder per agent run under its root folder.
type Store struct{ folder string }

// New returns a store rooted at folder, which need not exist yet.
func New(folder string) *Store { return &Store{folder: folder} }

// SaveLaunch creates the private run folder and its lock file, then replaces launch.json.
func (s *Store) SaveLaunch(launch agentrun.Launch) error {
	dir, err := s.runDir(launch.ID)
	if err != nil {
		return err
	}

	data, err := json.Marshal(launch)
	if err != nil {
		return fmt.Errorf("marshal launch %s: %w", launch.ID, err)
	}

	driver := host.New()

	err = errors.Join(
		driver.MakePrivate(s.folder),
		driver.MakePrivate(dir),
		atomicfile.Create(filepath.Join(dir, lockName)),
	)
	if err != nil {
		return fmt.Errorf("prepare run folder %s: %w", launch.ID, err)
	}

	return wrapErr("write "+launchName, atomicfile.Replace(filepath.Join(dir, launchName), data))
}

// Launch returns the saved launch record for runID, or [agentrun.ErrNotFound].
func (s *Store) Launch(runID string) (agentrun.Launch, error) {
	var launch agentrun.Launch

	err := s.readJSON(runID, launchName, &launch)
	if err == nil && launch.ID != runID {
		return agentrun.Launch{}, fmt.Errorf(
			"launch for %s contains ID %q: %w", runID, launch.ID, os.ErrInvalid,
		)
	}

	return launch, err
}

// Launches returns readable launch records, newest first then by ID, skipping damaged folders.
func (s *Store) Launches() ([]agentrun.Launch, error) {
	entries, err := os.ReadDir(s.folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("list agent runs: %w", err)
	}

	var launches []agentrun.Launch

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		launch, readErr := s.Launch(entry.Name())
		// ast-grep-ignore: fault-handling-002 -- Skip one damaged folder so it doesn't hide the other runs.
		if readErr != nil {
			slog.Warn("skipping damaged agent run record", "id", entry.Name(), "reason", readErr)

			continue
		}

		launches = append(launches, launch)
	}

	slices.SortFunc(launches, func(first, second agentrun.Launch) int {
		return cmp.Or(second.CreatedAt.Compare(first.CreatedAt), cmp.Compare(first.ID, second.ID))
	})

	return launches, nil
}

// SaveResult replaces result.json for an existing run.
func (s *Store) SaveResult(result agentrun.Result) error {
	dir, err := s.runDir(result.ID)
	if err != nil {
		return err
	}

	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("marshal result %s: %w", result.ID, err)
	}

	return wrapErr("write "+resultName, atomicfile.Replace(filepath.Join(dir, resultName), data))
}

// Result returns the saved result record for id, or [agentrun.ErrNotFound].
func (s *Store) Result(id string) (agentrun.Result, error) {
	var result agentrun.Result

	err := s.readJSON(id, resultName, &result)

	return result, err
}

// AppendTranscript appends part as supplied, without adding a line break.
// Callers can hold Lock across reading the current size and appending a part.
func (s *Store) AppendTranscript(id string, part []byte) error {
	dir, err := s.runDir(id)
	if err != nil {
		return err
	}

	//nolint:gosec // The ID was checked and the file name is fixed.
	file, err := os.OpenFile(
		filepath.Join(dir, transcriptName),
		os.O_WRONLY|os.O_CREATE|os.O_APPEND,
		transcriptMode,
	)
	if err != nil {
		return wrapErr("open transcript for append", err)
	}

	_, err = file.Write(part)

	return wrapErr("append transcript", errors.Join(err, file.Close()))
}

// TranscriptSize returns the byte count of the saved transcript, or zero if the
// run exists and has no transcript.
func (s *Store) TranscriptSize(id string) (int64, error) {
	dir, err := s.runDir(id)
	if err != nil {
		return 0, err
	}

	info, err := os.Stat(filepath.Join(dir, transcriptName))
	if err != nil {
		return 0, transcriptErr(dir, err)
	}

	return info.Size(), nil
}

// OpenTranscript opens the transcript at a non-negative byte offset. Reading
// gives EOF when an existing run has no transcript or the offset is past the end.
func (s *Store) OpenTranscript(id string, offset int64) (io.ReadCloser, error) {
	dir, err := s.runDir(id)
	if err != nil {
		return nil, err
	}

	if offset < 0 {
		return nil, fmt.Errorf("negative transcript offset %d: %w", offset, os.ErrInvalid)
	}

	//nolint:gosec // The ID was checked and the file name is fixed.
	file, err := os.Open(filepath.Join(dir, transcriptName))
	if err != nil {
		err = transcriptErr(dir, err)
		if err == nil {
			return io.NopCloser(bytes.NewReader(nil)), nil
		}

		return nil, err
	}

	_, err = file.Seek(offset, io.SeekStart)
	if err != nil {
		return nil, fmt.Errorf("seek transcript: %w", errors.Join(err, file.Close()))
	}

	return file, nil
}

func transcriptErr(dir string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		// A missing transcript is empty only if its run folder still exists.
		_, err = os.Stat(dir)
	}

	return wrapErr("read transcript", err)
}

// Lock waits for exclusive access to an existing run and returns its release
// function. The operating system also releases the lock when its holder exits.
func (s *Store) Lock(ctx context.Context, id string) (func() error, error) {
	dir, err := s.runDir(id)
	if err != nil {
		return nil, err
	}

	held, err := host.New().WaitLock(ctx, filepath.Join(dir, lockName), files.Exclusive)
	if err != nil {
		return nil, wrapErr("lock agent run", err)
	}

	return held.Unlock, nil
}

// SaveFile replaces change.patch, draft.md, or checks.log in an existing run folder.
func (s *Store) SaveFile(id, name string, data []byte) error {
	dir, err := s.runDir(id)
	if err != nil {
		return err
	}

	switch name {
	case "change.patch", "draft.md", "checks.log":
		return wrapErr("write "+name, atomicfile.Replace(filepath.Join(dir, name), data))
	default:
		return fmt.Errorf("save %q: %w", name, errInvalidFile)
	}
}

func (s *Store) runDir(runID string) (string, error) {
	err := agentrun.CheckID(runID)
	if err != nil {
		return "", fmt.Errorf("agent run ID: %w", err)
	}

	return filepath.Join(s.folder, runID), nil
}

func (s *Store) readJSON(runID, name string, target any) error {
	dir, err := s.runDir(runID)
	if err != nil {
		return err
	}

	//nolint:gosec // runID is checked by agentrun.CheckID and name is a package constant.
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return wrapErr("read "+name+" for "+runID, err)
	}

	err = json.Unmarshal(data, target)
	if err != nil {
		return fmt.Errorf("decode %s for %s: %w", name, runID, err)
	}

	return nil
}

func wrapErr(action string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s: %w", action, agentrun.ErrNotFound)
	}

	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}

	return nil
}
