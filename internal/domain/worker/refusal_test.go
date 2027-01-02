// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

func TestPermanent(t *testing.T) {
	t.Parallel()

	for reason, want := range map[string]bool{
		worker.ImageNotFound: true, worker.ImageInvalid: true, worker.DiskFull: false,
		worker.RegistryUnreachable: false, worker.ImageElsewhere: false,
		worker.PreparationFailed: false, worker.NoProgress: false, "something-new": false,
	} {
		if worker.Permanent(reason) != want {
			t.Errorf("%s: got %t", reason, !want)
		}
	}
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()

	for refusals, minutes := range []int{1, 1, 2, 4, 8, 10, 10} {
		if got := worker.RetryDelay(refusals); got != time.Duration(minutes)*time.Minute {
			t.Errorf("after %d: got %s", refusals, got)
		}
	}

	if got := worker.RetryDelay(1 << 40); got != 10*time.Minute {
		t.Errorf("after very many: got %s", got)
	}
}

// Safety: no text of a worker keeps a control character, and none is too long.
func TestCleanText(t *testing.T) {
	t.Parallel()

	const escape = "a\x1b[2Jb\r\n\u202ec\u2028d\x00"
	if got := worker.CleanText(escape); got != "a [2Jb   c d" {
		t.Errorf("got %q", got)
	}

	rapid.Check(t, func(run *rapid.T) {
		text := rapid.StringN(0, 3*worker.MaxRefusalText, -1).Draw(run, "text")
		got := worker.CleanText(
			text + rapid.SampledFrom([]string{"", "\x07", strings.Repeat("x", 300)}).
				Draw(run, "tail"),
		)

		if !utf8.ValidString(got) || utf8.RuneCountInString(got) > worker.MaxRefusalText ||
			strings.ContainsFunc(got, func(r rune) bool { return !unicode.IsGraphic(r) }) {
			run.Fatalf("got %q", got)
		}
	})
}

func TestRefusalError(t *testing.T) {
	t.Parallel()

	var refused error = worker.RefusalError{Answer: "not-found"}

	if !strings.HasSuffix(refused.Error(), ": not-found") {
		t.Errorf("got %q", refused.Error())
	}
}
