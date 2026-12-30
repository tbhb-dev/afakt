// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// shown writes the pieces through a terminal writer, and returns what the terminal got.
func shown(t *testing.T, pieces ...string) string {
	t.Helper()

	var out strings.Builder

	text := cli.NewTerminalText(&out)

	for _, piece := range pieces {
		count, err := text.Write([]byte(piece))
		if err != nil || count != len(piece) {
			t.Fatalf("write %q: %d, %v", piece, count, err)
		}
	}

	err := text.Flush()
	if err != nil {
		t.Fatal(err)
	}

	return out.String()
}

// A text reads the same, however it arrives.
func TestTerminalText(t *testing.T) {
	t.Parallel()

	const kept = "a\tb\r\nc\n\x1b[31mred\x1b[0m \x1b[00;34mfolder\x1b[m \x1b[;38;5;196;48;2;1;2;3mX" +
		"\x1b[38:2::1:2:3m\x1b[48:5:9m\x1b[30;47;90;97;100;107;39;49m می\u200cخواهم 👩\u200d💻 é\ufffd"

	for name, test := range map[string]struct{ text, want string }{
		"plain output":     {kept, kept},
		"clipboard":        {"\x1b]52;c;aGk=\a", `\x1b]52;c;aGk=\a`},
		"erased line":      {"safe\x1b[2K\rfake\n", `safe\x1b[2K\rfake` + "\n"},
		"return alone":     {"safe\rfake\r", `safe\rfake\r`},
		"moved cursor":     {"\x1b[1A\x1b[H", `\x1b[1A\x1b[H`},
		"query":            {"\x1b[6n\x1b[c", `\x1b[6n\x1b[c`},
		"hidden text":      {"\x1b[8mx\x1b[31;8m\x1b[5m", `\x1b[8mx\x1b[31;8m\x1b[5m`},
		"private style":    {"\x1b[>4;2m\x1b[?25l", `\x1b[>4;2m\x1b[?25l`},
		"bold":             {"\x1b[1mx\x1b[22m", `\x1b[1mx\x1b[22m`},
		"faint":            {"\x1b[2m", `\x1b[2m`},
		"italic":           {"\x1b[3mx\x1b[23m", `\x1b[3mx\x1b[23m`},
		"underline":        {"\x1b[4mx\x1b[24m\x1b[4:3m", `\x1b[4mx\x1b[24m\x1b[4:3m`},
		"reverse":          {"\x1b[7mx\x1b[27m", `\x1b[7mx\x1b[27m`},
		"style and color":  {"\x1b[01;34mfolder\x1b[0m", `\x1b[01;34mfolder` + "\x1b[0m"},
		"style in a color": {"\x1b[38;5;4:3m\x1b[48;2;1;2;4:3m", `\x1b[38;5;4:3m\x1b[48;2;1;2;4:3m`},
		"half a color":     {"\x1b[38m\x1b[38;5m\x1b[48;2;1m\x1b[38;9;1m", `\x1b[38m\x1b[38;5m\x1b[48;2;1m\x1b[38;9;1m`},
		"long sequence":    {"\x1b[" + strings.Repeat("1;", 40) + "m", `\x1b[` + strings.Repeat("1;", 40) + "m"},
		"turned text":      {"a\u202eb\u2066c\u200fd\u061c", `a\u202eb\u2066c\u200fd\u061c`},
		"delete":           {"a\x7fb\bc\x00", `a\x7fb\bc\x00`},
		"second set":       {"\u009b2J\u0085", `\u009b2J\u0085`},
		"bytes of no text": {"\x9b2J\xff", `\x9b2J\xff`},
		"cut off color":    {"x\x1b[3", `x\x1b[3`},
		"cut off escape":   {"x\x1b", `x\x1b`},
		"cut off letter":   {"x\xe2\x80", `x\xe2\x80`},
	} {
		for cut := range len(test.text) + 1 {
			got := shown(t, test.text[:cut], test.text[cut:])
			if got != test.want {
				t.Errorf("%s, cut at %d: got %q, want %q", name, cut, got, test.want)
			}
		}

		single := make([]string, len(test.text))
		for at := range single {
			single[at] = test.text[at : at+1]
		}

		if got := shown(t, single...); got != test.want {
			t.Errorf("%s, byte by byte: got %q, want %q", name, got, test.want)
		}
	}
}

// Text that can't change any more goes out at once, for a command that follows output.
func TestTerminalTextDoesNotWait(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	text := cli.NewTerminalText(&out)

	_, err := text.Write([]byte("ready\n\x1b[3"))
	if err != nil || out.String() != "ready\n" {
		t.Errorf("got %q, %v", out.String(), err)
	}
}
