// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Look for the keys without a terminal.

import (
	"bytes"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// The forms of Ctrl-P and Ctrl-Q as terminals send them, written out again here.
const (
	plainP, plainQ = "\x10", "\x11"
	kittyP, kittyQ = "\x1b[112;5u", "\x1b[113;5u"
	xtermP, xtermQ = "\x1b[27;5;112~", "\x1b[27;5;113~"
)

// The keys count in the read that completes them, however the reads cut them.
// Nothing else counts, not even one key of a form with one of another.
func TestLeaveKeys(t *testing.T) {
	t.Parallel()

	pieces := []string{
		plainP, plainQ, kittyP, kittyQ, xtermP, xtermQ,
		plainP + plainQ, kittyP + kittyQ, xtermP + xtermQ,
		"a", "\r", "\x03", "\x1b", "\x1b[A", "\x1b[27;5;11", "3u",
	}

	rapid.Check(t, func(run *rapid.T) {
		typed := strings.Join(rapid.SliceOf(rapid.SampledFrom(pieces)).Draw(run, "keys"), "")
		end := len(typed) + 1 // Where the first form ends.

		for _, form := range []string{plainP + plainQ, kittyP + kittyQ, xtermP + xtermQ} {
			if at := strings.Index(typed, form); at >= 0 {
				end = min(end, at+len(form))
			}
		}

		var watch keyWatch

		for read := 0; read < len(typed); {
			next := read + rapid.IntRange(1, min(len(typed)-read, 30)).Draw(run, "read")
			left := watch.left([]byte(typed[read:next]))

			if left != (end <= next) {
				run.Fatalf("after %q of %q: left %t", typed[:next], typed, left)
			}

			if left {
				return
			}

			read = next
		}
	})
}

// A read of one byte keeps the most of the earlier reads.
func TestLeaveKeysByteByByte(t *testing.T) {
	t.Parallel()

	for _, form := range []string{plainP + plainQ, kittyP + kittyQ, xtermP + xtermQ} {
		var watch keyWatch

		typed := append(bytes.Repeat([]byte("x"), 100), form...)
		for at := range typed {
			if left := watch.left(typed[at : at+1]); left != (at == len(typed)-1) {
				t.Errorf("%q: left %t at byte %d", form, left, at)
			}
		}
	}
}
