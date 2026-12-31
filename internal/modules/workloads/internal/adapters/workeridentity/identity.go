// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workeridentity keeps the worker's identity while the program holds its data folder lock.
package workeridentity

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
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
	ID  string `json:"id"`
	Run int64  `json:"run"`
}

// Open advances the run on disk before returning it. The program holds the
// folder lock until all users of the identity have stopped.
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

	identity := &app.Identity{
		ID:    next.ID,
		Run:   next.Run,
		Renew: nil,
		Close: func() error { return nil },
	}
	identity.Renew = func() error {
		fresh := first()

		err := save(path, fresh)
		if err != nil {
			return fmt.Errorf("check worker.json: %w", err)
		}

		identity.ID, identity.Run = fresh.ID, fresh.Run

		return nil
	}

	return identity, nil
}

func first() record { return record{ID: typeid.New("worker", time.Now(), idbytes.New()), Run: 1} }

func save(path string, next record) error {
	data := fmt.Appendf(nil, `{"id":%q,"run":%d}`, next.ID, next.Run)
	err := atomicfile.Replace(path, data)

	// Keep a new temporary filename from looking like a new failure.
	if cause, ok := errors.AsType[*os.PathError](err); ok {
		return fmt.Errorf("save identity: %w", cause.Err)
	}

	if rename, ok := errors.AsType[*os.LinkError](err); ok {
		return fmt.Errorf("save identity: %w", rename.Err)
	}

	return errors.Join(err)
}

func advance(path string) (record, error) {
	var saved record

	info, err := os.Lstat(path)

	switch {
	case errors.Is(err, os.ErrNotExist):
		return first(), nil
	case err != nil:
		return saved, errors.Join(err)
	case !info.Mode().IsRegular():
		return saved, fmt.Errorf("expected a regular file: %w", os.ErrInvalid)
	}

	data, err := atomicfile.Read(path)
	if err != nil {
		return saved, err
	}

	err = json.Unmarshal(data, &saved, json.RejectUnknownMembers(true))
	if err != nil {
		return saved, fmt.Errorf("read identity: %w", err)
	}

	id, err := typeid.Parse("worker", saved.ID)
	if err != nil || id != saved.ID {
		return saved, fmt.Errorf("invalid worker ID: %w", typeid.ErrID)
	}

	if saved.Run < 1 || saved.Run >= maxRun {
		return saved, fmt.Errorf("invalid run: %w", os.ErrInvalid)
	}

	saved.Run++

	return saved, nil
}
