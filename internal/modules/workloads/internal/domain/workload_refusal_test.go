// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func TestPermanent(t *testing.T) {
	t.Parallel()

	for reason, want := range map[string]bool{
		domain.ImageNotFound: true, domain.ImageInvalid: true, domain.DiskFull: false,
		domain.RegistryUnreachable: false, domain.ImageElsewhere: false,
		domain.PreparationFailed: false, domain.NoProgress: false, "something-new": false,
	} {
		if domain.Permanent(reason) != want {
			t.Errorf("%s: got %t", reason, !want)
		}
	}
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()

	for refusals, minutes := range []int{1, 1, 2, 4, 8, 10, 10} {
		if got := domain.RetryDelay(refusals); got != time.Duration(minutes)*time.Minute {
			t.Errorf("after %d: got %s", refusals, got)
		}
	}

	if got := domain.RetryDelay(1 << 40); got != 10*time.Minute {
		t.Errorf("after very many: got %s", got)
	}
}

// Safety: no text of a worker keeps a control character, and none is too long.
func TestCleanText(t *testing.T) {
	t.Parallel()

	const escape = "a\x1b[2Jb\r\n\u202ec\u2028d\x00"
	if got := domain.CleanText(escape); got != "a [2Jb   c d" {
		t.Errorf("got %q", got)
	}

	full := strings.Repeat("é", domain.MaxRefusalText)
	if got := domain.CleanText(full + "x"); got != full {
		t.Errorf("cleaned long text to %d runes, want %d unchanged runes",
			utf8.RuneCountInString(got), domain.MaxRefusalText)
	}

	rapid.Check(t, func(run *rapid.T) {
		text := rapid.StringN(0, 3*domain.MaxRefusalText, -1).Draw(run, "text")
		got := domain.CleanText(
			text + rapid.SampledFrom([]string{"", "\x07", strings.Repeat("x", 300)}).
				Draw(run, "tail"),
		)

		if !utf8.ValidString(got) || utf8.RuneCountInString(got) > domain.MaxRefusalText ||
			strings.ContainsFunc(got, func(r rune) bool { return !unicode.IsGraphic(r) }) {
			run.Fatalf("got %q", got)
		}
	})
}

// A worker's error ends with the path of its log, which a long cause mustn't cut off.
func TestShortText(t *testing.T) {
	t.Parallel()

	short := strings.Repeat("é", domain.MaxRefusalText)
	if got := domain.ShortText(short); got != short {
		t.Errorf("cut a text that fits: %q", got)
	}

	const path = ": its log is /data/logs/0123456789abcdef01234567.failed.log"

	got := domain.ShortText("the workload ended: " + strings.Repeat("é", 400) + path)
	if utf8.RuneCountInString(got) != domain.MaxRefusalText ||
		!strings.HasPrefix(got, "the workload ended: ") || !strings.HasSuffix(got, path) {
		t.Errorf("got %q", got)
	}
}

func TestExplain(t *testing.T) {
	t.Parallel()

	const words = "its log is /logs/a\x1b.failed.log"

	for name, test := range map[string]struct {
		reason, message, ended, want string
	}{
		"a failed boot":  {"boot-failed", words, "boot-failed", "its log is /logs/a .failed.log"},
		"no words":       {"boot-failed", "", "boot-failed", ""},
		"no reason":      {"", words, "", ""},
		"another reason": {"boot-failed", words, "stopped", ""},
	} {
		var (
			instance domain.InstanceRecord
			result   workloads.Result
		)

		instance.Reason = test.ended
		result.Reason, result.Message = test.reason, test.message

		got := domain.Explain(instance, "w1", result)
		if got.RefusalMessage != test.want ||
			test.want != "" && (got.RefusedBy != "w1" || got.RefusalReason != test.reason) ||
			test.want == "" && (got.RefusedBy != "" || got.RefusalReason != "") {
			t.Errorf("%s: got %q by %q for %q", name, got.RefusalMessage, got.RefusedBy,
				got.RefusalReason)
		}
	}
}
