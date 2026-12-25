// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"bytes"
	"slices"
)

// leaveKeys are the forms of Ctrl-P and then Ctrl-Q, which leave a shell.
//
//nolint:gochecknoglobals // a table that nothing changes
var leaveKeys = [][]byte{
	[]byte("\x10\x11"),                     // As usual.
	[]byte("\x1b[112;5u\x1b[113;5u"),       // After a program turned on kitty's form.
	[]byte("\x1b[27;5;112~\x1b[27;5;113~"), // The same for xterm's form.
}

// keyWatch finds the leave keys in the input of a terminal, however the reads cut
// it. It holds no input back, so Ctrl-P alone reaches the shell at once.
type keyWatch struct {
	tail []byte // The end of the earlier reads.
}

// left reports whether the leave keys are complete with data. A nil watch has none.
func (w *keyWatch) left(data []byte) bool {
	if w == nil {
		return false
	}

	w.tail = append(w.tail, data...)
	found := slices.ContainsFunc(leaveKeys, func(keys []byte) bool {
		return bytes.Contains(w.tail, keys)
	})

	// The next read can complete a form that misses only its last byte.
	longest := slices.MaxFunc(leaveKeys, func(a, b []byte) int { return len(a) - len(b) })
	if extra := len(w.tail) - (len(longest) - 1); extra > 0 {
		w.tail = w.tail[:copy(w.tail, w.tail[extra:])]
	}

	return found
}
