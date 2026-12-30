// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"fmt"
	"os"

	"go.tbhb.dev/afakt/internal/platform/bytesize"
)

// Config is what the module reads when a program starts: what the computer's
// owner keeps for other things than workloads.
type Config struct {
	ReservedMemory string `toml:"reserved_memory"` // A size, such as 8GiB.
	ReservedCPUs   int    `toml:"reserved_cpus"`
	// ReservedBytes is ReservedMemory in bytes.
	ReservedBytes int64 `toml:"-"`
}

const defaultReserve int64 = 8 << 30 // 8GiB, in bytes.

// DefaultConfig returns the configuration of a module that nothing configures.
func DefaultConfig() Config {
	return Config{ReservedMemory: "8GiB", ReservedCPUs: 0, ReservedBytes: defaultReserve}
}

// Validate refuses a reserve that can't be one, and counts its bytes.
func (c *Config) Validate() error {
	const maxCPUs = 65535 // The most that a report can give.

	bytes, err := bytesize.ParseBytes(c.ReservedMemory)
	if err != nil {
		return fmt.Errorf("workloads.reserved_memory must be a size such as 8GiB: %w", err)
	}

	if c.ReservedCPUs < 0 || c.ReservedCPUs > maxCPUs {
		return fmt.Errorf("workloads.reserved_cpus must be from 0 to %d: %w",
			maxCPUs, os.ErrInvalid)
	}

	c.ReservedBytes = bytes

	return nil
}
