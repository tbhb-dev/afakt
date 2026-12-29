// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Worker holds the settings of a named worker: what the computer's owner keeps
// for other things than workloads.
type Worker struct {
	ReservedMemory string `toml:"reserved_memory"` // A size, such as 8GiB.
	ReservedCPUs   int    `toml:"reserved_cpus"`
	// ReservedBytes is ReservedMemory in bytes.
	ReservedBytes int64 `toml:"-"`
}

// The TOML library returns a pointer.
var _ error = (*toml.DecodeError)(nil)

const (
	workerTable          = "worker"
	defaultReserve int64 = 8 << 30 // 8GiB, in bytes.
)

var errCommittedWorker = errors.New("committed config cannot set the [worker] table")

func defaultWorker() Worker {
	return Worker{ReservedMemory: "8GiB", ReservedCPUs: 0, ReservedBytes: defaultReserve}
}

// checkTables refuses a committed file that sets listeners, service addresses or
// the worker's table, and then checks the reserve as the files leave it.
func (c *Config) checkTables(committed, listeners, reserve bool) error {
	switch {
	case committed && listeners:
		return errCommittedServer
	case committed && reserve:
		return errCommittedWorker
	default:
		return c.Worker.check()
	}
}

// check refuses a reserve that can't be one, and counts its bytes.
func (w *Worker) check() error {
	const maxCPUs = 65535 // The most that a report can give.

	bytes, err := worker.ParseBytes(w.ReservedMemory)
	if err != nil {
		return fmt.Errorf("worker.reserved_memory must be a size such as 8GiB: %w", err)
	}

	if w.ReservedCPUs < 0 || w.ReservedCPUs > maxCPUs {
		return fmt.Errorf("worker.reserved_cpus must be from 0 to %d: %w", maxCPUs, os.ErrInvalid)
	}

	w.ReservedBytes = bytes

	return nil
}

// decodeError says which key of the worker's table a file got wrong.
func decodeError(source string, err error) error {
	invalid, ok := errors.AsType[*toml.DecodeError](err)
	if ok && len(invalid.Key()) > 0 && invalid.Key()[0] == workerTable {
		return fmt.Errorf("config file (%s): %s: %w", source, strings.Join(invalid.Key(), "."), err)
	}

	return fmt.Errorf("config file (%s): expected port = 0..65535: %w", source, err)
}
