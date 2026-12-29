// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker describes what a named worker reports about its computer.
package worker

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// ErrNameInUse means that the report can't register this ID under this name.
var ErrNameInUse = errors.New("worker name in use")

// Report contains the worker's part of its record. An empty reason means ready.
type Report struct {
	ID, Name, Version            string
	OS, Architecture, Hypervisor string
	Run, Sequence                int
	Capacity, Allocatable        Resources
	OverheadMemoryBytes          int64
	NotReadyReason               string
	// Starts has the starts on the worker, and Complete says that it has all of them.
	Starts   []StartReport
	Complete bool
	// Control is the last control number that the worker has stored. It's nil if
	// the report has none.
	Control *int64
}

// Resources describes the size of the computer or the part available for workloads.
type Resources struct {
	CPUs        int
	MemoryBytes int64
	Workloads   int
}

// Less returns what remains of r for workloads after the owner's reserve of
// processors and memory, neither of which is negative. It's never below zero.
func (r Resources) Less(reserve Resources) Resources {
	r.CPUs = max(r.CPUs-reserve.CPUs, 0)
	r.MemoryBytes = max(r.MemoryBytes-reserve.MemoryBytes, 0)

	return r
}

var memory = regexp.MustCompile(`^([0-9]+)(B|KiB|MiB|GiB|TiB)$`)

// ParseBytes converts a whole number in binary units to bytes.
func ParseBytes(value string) (int64, error) {
	parts := memory.FindStringSubmatch(value)
	if parts == nil {
		return 0, strconv.ErrSyntax
	}

	// Leave room for the unit before shifting, including the sign bit.
	const unitBits, width = 10, 64

	shift := unitBits * strings.IndexByte("BKMGT", parts[2][0])

	count, err := strconv.ParseInt(parts[1], 10, width-shift)
	if err != nil {
		return 0, strconv.ErrRange
	}

	return count << shift, nil
}

// FormatBytes writes a number of bytes, which isn't negative, in the largest
// binary unit that keeps it a whole number. [ParseBytes] reads it back.
func FormatBytes(count int64) string {
	const step = 1 << 10 // Each unit is this many of the one before.

	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	unit := 0

	for count != 0 && count%step == 0 && unit < len(units)-1 {
		count, unit = count/step, unit+1
	}

	return strconv.FormatInt(count, 10) + units[unit]
}

// Newer reports whether a report follows the saved one, counting runs first.
func Newer(run, sequence, lastRun, lastSequence int64) bool {
	return run > lastRun || run == lastRun && sequence > lastSequence
}
