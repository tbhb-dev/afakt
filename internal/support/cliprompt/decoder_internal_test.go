// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"testing"
)

const (
	start = "\x1b[200~"
	end   = "\x1b[201~"
)

func feed(d *decoder, input string) []key {
	var keys []key

	for _, char := range []byte(input) {
		if pressed, ok := d.next(char); ok {
			keys = append(keys, pressed)
		}
	}

	return keys
}

// String names a key in a paste in:x, and one after a paste after:x.
func (k key) String() string {
	return map[bool]string{true: "in:"}[k.inPaste] +
		map[bool]string{true: "after:"}[k.pasted] + strconv.QuoteRuneToASCII(rune(k.char))
}

// TestDecoder wants the keys, and whether something is unfinished.
func TestDecoder(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]string{
		"é\x7f":                     `['\u00c3' '\u00a9' '\x7f'] false`,
		start + "a\r" + end + "\r":  `[in:'a' in:'\r' after:'\r'] false`,
		start + end + start + "b":   `[in:after:'b'] true`,
		start + "a\x03" + end + "b": `[in:'a' in:'\x03' after:'b'] false`,
		start + "a\x1b[20" + "1~b":  `[in:'a' after:'b'] false`,
		"\x1b[20":                   `[] true`,
		"\x1b" + start + "a":        `[in:'a'] true`,
		"\x1b[<" + start + "a":      `[in:'a'] true`,
		end + "b":                   `['b'] false`,
		"\x1b[1200~\x1b[11200~\x1b[2001~\x1b[200@a": `['a'] false`,
		"\x1b[Aa\x1bOBb\x1bxc":                      `['a' 'b' 'c'] false`,
		"\x1b]11;rgb:1/2/3\x1b\\a":                  `['a'] false`,
		"\x1b]11;rgb:1/2/3\aa":                      `['\a' 'a'] false`,
		"\x1bPa\x1b_a\x1b^a\x1bXa":                  `[] true`,
		"\x1b\r\x1b[2\x04\x1b]1\x03a":               `['\r' '\x04' '\x03' 'a'] false`,
	} {
		var d decoder

		if got := fmt.Sprint(feed(&d, input), " ", d.unfinished()); got != want {
			t.Errorf("%q: got %s, want %s", input, got, want)
		}
	}
}

// FuzzDecoder types Ctrl+C, Ctrl+D, a marked paste of pasted and Enter after any
// input.
func FuzzDecoder(f *testing.F) {
	f.Fuzz(func(t *testing.T, before, pasted []byte) {
		var typed decoder

		feed(&typed, string(before))

		// An ESC would start a sequence inside the paste.
		pasted = bytes.ReplaceAll(pasted, []byte{escape}, nil)
		want := append(make([]key, 0, len(pasted)+3),
			key{char: 0x03, inPaste: typed.inPaste, pasted: typed.pasted},
			key{char: 0x04, inPaste: typed.inPaste, pasted: typed.pasted})

		for _, char := range pasted {
			want = append(want, key{char: char, inPaste: true, pasted: typed.pasted})
		}

		want = append(want, key{char: '\r', inPaste: false, pasted: true})

		got := feed(&typed, "\x03\x04"+start+string(pasted)+end+"\r")
		if !slices.Equal(got, want) || typed.unfinished() {
			t.Fatalf("got %v, want %v, unfinished %t", got, want, typed.unfinished())
		}
	})
}
