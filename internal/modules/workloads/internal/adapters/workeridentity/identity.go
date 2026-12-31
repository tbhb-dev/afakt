// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workeridentity keeps the number of the worker's run while the program holds
// its data folder lock.
package workeridentity

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

const (
	recordName = "worker.json"
	maxRun     = 1<<53 - 1
)

// Path and rename errors from atomicfile are always pointers.
var (
	_ error = (*os.PathError)(nil)
	_ error = (*os.LinkError)(nil)
)

type record struct {
	Run int64 `json:"run"`
}

// Open advances the run on disk before returning it. The program holds the
// folder lock until all users of the run have stopped.
func Open(ctx context.Context, dir string) (*app.Identity, error) {
	if ctx.Err() != nil {
		return nil, errors.Join(ctx.Err())
	}

	path := filepath.Join(dir, recordName)

	next, err := advance(path)
	if err == nil {
		err = save(path, next)
	}

	if err != nil {
		return nil, fmt.Errorf("check worker.json: %w", err)
	}

	return &app.Identity{Run: next.Run, Close: func() error { return nil }}, nil
}

func save(path string, next record) error {
	data := fmt.Appendf(nil, `{"run":%d}`, next.Run)
	err := atomicfile.Replace(path, data)

	// Keep a new temporary filename from looking like a new failure.
	if cause, ok := errors.AsType[*os.PathError](err); ok {
		return fmt.Errorf("save the run: %w", cause.Err)
	}

	if rename, ok := errors.AsType[*os.LinkError](err); ok {
		return fmt.Errorf("save the run: %w", rename.Err)
	}

	return errors.Join(err)
}

func advance(path string) (record, error) {
	var saved record

	info, err := os.Lstat(path)

	switch {
	case errors.Is(err, os.ErrNotExist):
		return record{Run: 1}, nil
	case err != nil:
		return saved, errors.Join(err)
	case !info.Mode().IsRegular():
		return saved, fmt.Errorf("expected a regular file: %w", os.ErrInvalid)
	}

	data, err := atomicfile.Read(path)
	if err != nil {
		return saved, err
	}

	err = json.Unmarshal(data, &saved)
	if err != nil {
		return saved, fmt.Errorf("read the run: %w", err)
	}

	if saved.Run < 1 || saved.Run >= maxRun {
		return saved, fmt.Errorf("invalid run: %w", os.ErrInvalid)
	}

	saved.Run++

	return saved, nil
}
