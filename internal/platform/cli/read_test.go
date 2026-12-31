// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// hostile has what a terminal would act on: an escape sequence, a bell, DEL, a C1
// control and a character that turns the reading direction.
const hostile = "a\x1b[31m\a\x7f\u009b\u202eb"

// unprintable reports the characters that a terminal must not get from outside.
func unprintable(char rune) bool { return !unicode.IsPrint(char) }

// The JSON encoder returns a pointer.
var _ error = (*json.UnsupportedTypeError)(nil)

func TestEscape(t *testing.T) {
	t.Parallel()

	got := cli.Escape(hostile)
	if strings.ContainsFunc(got, unprintable) || got != `a\x1b[31m\a\x7f\u009b\u202eb` {
		t.Errorf("Escape = %q", got)
	}
}

// A letter that looks like another one is spelled out too.
func TestEscapeASCII(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"prod.example.com":   "prod.example.com",
		"pr\u043ed\x1b[2K\n": `pr\u043ed\x1b[2K\n`,
	} {
		if got := cli.EscapeASCII(text); got != want {
			t.Errorf("EscapeASCII(%q) = %q", text, got)
		}
	}
}

func TestWriteJSON(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	err := cli.WriteJSON(&out, hostile)
	if err != nil {
		t.Fatal(err)
	}

	line, ended := strings.CutSuffix(out.String(), "\n")
	if !ended || strings.ContainsFunc(line, unprintable) {
		t.Errorf("WriteJSON wrote %q", out.String())
	}

	var back string

	err = json.Unmarshal([]byte(line), &back)
	if err != nil || back != hostile {
		t.Errorf("read back %q, %v", back, err)
	}
}

func TestWriteJSONError(t *testing.T) {
	t.Parallel()

	err := cli.WriteJSON(failingWriter{}, 1)
	if !errors.Is(err, errPlain) {
		t.Errorf("write error: got %v", err)
	}

	var out strings.Builder

	err = cli.WriteJSON(&out, func() {})
	if _, ok := errors.AsType[*json.UnsupportedTypeError](err); !ok || out.Len() != 0 {
		t.Errorf("a function: wrote %q, %v", out.String(), err)
	}
}
