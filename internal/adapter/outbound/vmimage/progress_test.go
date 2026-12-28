// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage //nolint:testpackage // It ages the line, so a redraw is due at each move.

import (
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// Without a person to watch, nothing gets overwritten: a download is one whole line when
// bytes first arrive, and one at its end, whatever else happens in between.
func TestWholeLines(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		var (
			out     strings.Builder
			line    Progress
			arrived bool
		)

		line.Out = &out
		part := &meter{line: &line, total: 0, done: 0}
		part.begin(100e6)

		for range rapid.IntRange(0, 8).Draw(trial, "steps") {
			if !line.drawn.IsZero() {
				line.drawn = line.drawn.Add(-time.Hour) // A redraw would be due.
			}

			if rapid.Bool().Draw(trial, "say") {
				line.Say("server")
			} else {
				came := rapid.Bool().Draw(trial, "arrived")
				part.move(rapid.Int64Range(0, 100e6).Draw(trial, "done"), came)
				arrived = arrived || came
			}

			checkLines(trial, out.String(), map[bool]int{false: 0, true: 1}[arrived])
		}

		line.Finish()
		checkLines(trial, out.String(), map[bool]int{false: 0, true: 2}[arrived])
	})
}

// checkLines wants whole lines, and as many about the download as want says.
func checkLines(trial *rapid.T, out string, want int) {
	whole := out == "" || strings.HasSuffix(out, "\n")
	if !whole || strings.Contains(out, "\r") || strings.Contains(out, "\n\n") ||
		strings.Count(out, "Fetching images: ") != want {
		trial.Fatalf("want %d whole lines about the download, got %q", want, out)
	}
}
