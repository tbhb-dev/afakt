// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package capture keeps the output of other programs within a limit.
package capture

import (
	"fmt"
	"io"
)

// Limit returns a writer that forwards at most limit bytes to to, then discards
// input while still reporting success. It caps what a guest's console output can
// take of the host's disk. It isn't safe for concurrent use.
func Limit(to io.Writer, limit int) io.Writer { return &limited{to: to, left: limit} }

type limited struct {
	to   io.Writer
	left int
}

func (l *limited) Write(data []byte) (int, error) {
	kept := min(len(data), l.left)
	l.left -= kept

	_, err := l.to.Write(data[:kept])
	if err != nil {
		return 0, fmt.Errorf("write: %w", err)
	}

	return len(data), nil
}
