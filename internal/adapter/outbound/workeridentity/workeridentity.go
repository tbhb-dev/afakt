// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workeridentity keeps a worker's ID and run number beside its workloads.
package workeridentity

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/app/workerreport"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// File and rename errors from atomicfile are always pointers.
var (
	_ error = (*os.PathError)(nil)
	_ error = (*os.LinkError)(nil)
)

type record struct {
	ID  string `json:"id"`
	Run int    `json:"run"`
}

// Open saves the next run before giving the caller the identity and its lock.
func Open(ctx context.Context, log *slog.Logger, folder string) (*workerreport.Identity, error) {
	return open(ctx, log, folder, atomicfile.Replace)
}

func open(ctx context.Context, log *slog.Logger, folder string,
	replace func(string, []byte) error,
) (*workerreport.Identity, error) {
	path := filepath.Join(folder, "worker.lock")

	err := folders.PrepareDirectory(folder)
	if err == nil {
		err = atomicfile.Create(path)
	}

	if err != nil {
		return nil, err
	}

	lock, err := files.TryLock(path, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		log.InfoContext(ctx, "waiting for another worker to release worker.lock")
		lock, err = files.WaitLock(ctx, path, files.Exclusive)
	}

	if err != nil {
		return nil, err
	}

	if ctx.Err() != nil {
		return nil, errors.Join(ctx.Err(), lock.Unlock())
	}

	path = filepath.Join(folder, "worker.json")

	next, err := advance(path)
	if err == nil {
		err = save(path, next, replace)
	}

	if err != nil {
		return nil, errors.Join(fmt.Errorf("check worker.json: %w", err), lock.Unlock())
	}

	identity := &workerreport.Identity{ID: next.ID, Run: next.Run, Renew: nil, Close: lock.Unlock}
	// The lock stays held, so no other worker can read the old ID in between.
	identity.Renew = func() error {
		fresh := newRecord()

		err := save(path, fresh, replace)
		if err != nil {
			return fmt.Errorf("check worker.json: %w", err)
		}

		identity.ID, identity.Run = fresh.ID, fresh.Run

		return nil
	}

	return identity, nil
}

func newRecord() record {
	return record{ID: typeid.New("worker", time.Now(), idbytes.New()), Run: 1}
}

func save(path string, next record, replace func(string, []byte) error) error {
	// A canonical TypeID contains only ASCII letters, digits and an underscore.
	data := fmt.Appendf(nil, `{"id":%q,"run":%d}`, next.ID, next.Run)
	err := replace(path, data)

	// A different temporary name each time would look like a new failure.
	if cause, ok := errors.AsType[*os.PathError](err); ok {
		return fmt.Errorf("save: %w", cause.Err)
	}

	if rename, ok := errors.AsType[*os.LinkError](err); ok {
		return fmt.Errorf("save: %w", rename.Err)
	}

	return errors.Join(err)
}

func advance(path string) (record, error) {
	const maxRun = 1<<53 - 1 // api/server/v1/worker-report.json

	var saved record

	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return newRecord(), nil
	}

	if err != nil {
		return saved, errors.Join(err)
	}

	if !info.Mode().IsRegular() {
		return saved, fmt.Errorf("expected a regular file: %w", os.ErrInvalid)
	}

	data, err := atomicfile.Read(path)
	if err != nil {
		return saved, err
	}

	err = json.Unmarshal(data, &saved, json.RejectUnknownMembers(true))
	if err != nil {
		return saved, fmt.Errorf("repair the JSON: %w", err)
	}

	id, err := typeid.Parse("worker", saved.ID)
	if err != nil || id != saved.ID {
		return saved, fmt.Errorf("repair the worker ID: %w", typeid.ErrID)
	}

	if saved.Run < 1 || saved.Run >= maxRun {
		return saved, fmt.Errorf("expected run from 1 to %d: %w", maxRun-1, os.ErrInvalid)
	}

	saved.Run++

	return saved, nil
}
