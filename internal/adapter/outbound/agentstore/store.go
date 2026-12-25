// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentstore keeps records of local agent runs in private folders on the host.
package agentstore

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

const launchName, resultName, lockName = "launch.json", "result.json", "lock"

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
		files.Create(filepath.Join(dir, lockName)),
	)
	if err != nil {
		return fmt.Errorf("prepare run folder %s: %w", launch.ID, err)
	}

	return wrapErr("write "+launchName, files.Replace(filepath.Join(dir, launchName), data))
}

// Launch returns the saved launch record for id, or [agentrun.ErrNotFound].
func (s *Store) Launch(id string) (agentrun.Launch, error) {
	var launch agentrun.Launch

	err := s.readJSON(id, launchName, &launch)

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

	return wrapErr("write "+resultName, files.Replace(filepath.Join(dir, resultName), data))
}

// Result returns the saved result record for id, or [agentrun.ErrNotFound].
func (s *Store) Result(id string) (agentrun.Result, error) {
	var result agentrun.Result

	err := s.readJSON(id, resultName, &result)

	return result, err
}

// SaveFile replaces change.patch, draft.md, or checks.log in an existing run folder.
func (s *Store) SaveFile(id, name string, data []byte) error {
	dir, err := s.runDir(id)
	if err != nil {
		return err
	}

	switch name {
	case "change.patch", "draft.md", "checks.log":
		return wrapErr("write "+name, files.Replace(filepath.Join(dir, name), data))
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
