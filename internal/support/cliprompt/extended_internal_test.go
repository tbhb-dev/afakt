// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/support/cliprompt:cliprompt_test --test_arg=-rapid.seed=SEED

// extended draws an extended key in one of its two forms.
func extended(run *rapid.T, code, modifiers int, event string) string {
	if rapid.Bool().Draw(run, "xterm") {
		return fmt.Sprintf("\x1b[27;%d%s;%d~", modifiers, event, code)
	}

	return fmt.Sprintf("\x1b[%d%s;%d%s%su", code,
		rapid.SampledFrom([]string{"", ":67", ":68:100", "::99"}).Draw(run, "other codes"),
		modifiers, event,
		rapid.StringMatching(`(;[0-9:]{0,30}){0,4}`).Draw(run, "text and serial"))
}

// withCtrl draws the number for Ctrl and any other modifiers.
func withCtrl(run *rapid.T) int { return rapid.IntRange(0, 255).Draw(run, "modifiers") | 4 + 1 }

// dropped draws an escape sequence that misses Ctrl+C and Ctrl+D by one detail.
func dropped(run *rapid.T) string {
	code := rapid.SampledFrom([]int{'c', 'C', 'd', 'D'}).Draw(run, "code")

	switch rapid.IntRange(0, 4).Draw(run, "detail") {
	case 0:
		// Above ASCII, the code of the Latin key would count.
		return extended(run, rapid.IntRange(0, 127).Filter(func(code int) bool {
			return code&^0x20 != 'C' && code&^0x20 != 'D'
		}).Draw(run, "other key"), withCtrl(run), "")
	case 1:
		return extended(run, code, withCtrl(run)-4, "")
	case 2:
		return extended(run, code, withCtrl(run), ":3")
	case 3:
		mark := rapid.SampledFrom([]string{"<", "=", ">", "?", " ", "é"}).Draw(run, "mark")

		return "\x1b[" + mark + extended(run, code, withCtrl(run), "")[2:]
	default:
		sequence := extended(run, code, withCtrl(run), "")

		return sequence[:len(sequence)-1] + rapid.StringMatching(`[@-tv-}]`).Draw(run, "end")
	}
}

// TestExtendedKeys types text with dropped sequences in between, and then maybe an
// extended Ctrl+C or Ctrl+D. The input arrives in any parts. Only the text gets
// into the secret, also inside a paste.
func TestExtendedKeys(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var input, text strings.Builder

		input.WriteString(rapid.SampledFrom([]string{"", start}).Draw(run, "paste"))

		for range rapid.IntRange(0, 4).Draw(run, "sequences") {
			typed := rapid.StringMatching(`[ -~]{0,5}`).Draw(run, "text")
			input.WriteString(typed + dropped(run))
			text.WriteString(typed)
		}

		want := io.EOF // Without a key, the prompt still waits.

		if last := rapid.SampledFrom([]string{"", "cC", "dD"}).Draw(run, "key"); last != "" {
			code := rapid.SampledFrom([]byte(last)).Draw(run, "code")
			event := rapid.SampledFrom([]string{"", ":", ":1", ":2"}).Draw(run, "event")
			input.WriteString(extended(run, int(code), withCtrl(run), event))

			want = ErrCanceled

			switch {
			case last == "dD" && strings.HasPrefix(input.String(), start):
				want = io.EOF // It belongs to the paste.
			case last == "dD" && text.Len() > 0:
				want = nil
			}
		}

		var terminal reader

		rest := input.String()
		terminal.read = func(_ int, _ time.Duration, buf []byte) (int, error) {
			if rest == "" {
				return 0, io.EOF
			}

			count := copy(buf, rest[:rapid.IntRange(1, len(rest)).Draw(run, "part")])
			rest = rest[count:]

			return count, nil
		}

		typed := newEntry()

		err := terminal.answer(t.Context(), typed.take)
		if !errors.Is(err, want) || string(typed.value) != text.String() {
			run.Fatalf("%q: got %q, %v, want %q, %v",
				input.String(), []byte(typed.value), err, text.String(), want)
		}
	})
}
