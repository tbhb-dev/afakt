// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vendortool finds and runs vendor tools in private temporary homes
// and cleans up recorded tool process groups after a crash.
package vendortool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

const (
	processFile    = "process"
	privateDirPerm = 0o700
	removeTimeout  = 2 * time.Second
	removeRetry    = 25 * time.Millisecond
)

// Homes manages private temporary homes for vendor tools under Root.
type Homes struct{ Root string }

// Make creates Root if missing (mode 0700) and returns a new empty home folder
// below it (mode 0700).
func (h Homes) Make() (string, error) {
	err := os.MkdirAll(h.Root, privateDirPerm)
	if err != nil {
		return "", fmt.Errorf("create homes root: %w", err)
	}

	dir, err := os.MkdirTemp(h.Root, "home-*")
	if err != nil {
		return "", fmt.Errorf("create home: %w", err)
	}

	return dir, nil
}

// Remove deletes home, retrying briefly if a dying process still writes inside it.
func (h Homes) Remove(home string) error {
	// ast-grep-ignore: fault-handling-003 -- Waits for a process that's ending, with a last try after about 2 seconds.
	for deadline := time.Now().Add(removeTimeout); ; time.Sleep(removeRetry) {
		err := os.RemoveAll(home)
		if err == nil {
			return nil
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("remove home: %w", err)
		}
	}
}

// Sweep ends recorded running tool groups under Root and removes all homes.
// A missing Root is not an error.
func (h Homes) Sweep(ctx context.Context) error {
	entries, err := os.ReadDir(h.Root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read homes root: %w", err)
	}

	var errs []error

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		home := filepath.Join(h.Root, entry.Name())
		sweepProcess(ctx, filepath.Join(home, processFile))

		err := h.Remove(home)
		if err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func sweepProcess(ctx context.Context, path string) {
	//nolint:gosec // Reads the process identity record inside a managed home.
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}

	recorded := strings.TrimSpace(string(data))

	pidStr, _, ok := strings.Cut(recorded, " ")
	if !ok {
		return
	}

	pid, err := strconv.Atoi(pidStr)
	if err != nil || pid <= 1 {
		return
	}

	current, err := process.Identity(ctx, pid)
	if err == nil && current == recorded {
		_ = process.KillGroup(ctx, pid)
	}
}
