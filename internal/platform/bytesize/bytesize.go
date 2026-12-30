// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package bytesize reads and writes sizes in binary units, such as 8GiB.
package bytesize

import (
	"regexp"
	"strconv"
	"strings"
)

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
