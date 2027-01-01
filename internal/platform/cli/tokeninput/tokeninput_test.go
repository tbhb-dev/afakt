// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package tokeninput_test

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf16"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/tokeninput"
)

func wide(order binary.AppendByteOrder, text string) string {
	data := order.AppendUint16(nil, 0xFEFF)
	for _, unit := range utf16.Encode([]rune(text)) {
		data = order.AppendUint16(data, unit)
	}

	return string(data)
}

func TestReadSourcesAndMarks(t *testing.T) {
	t.Parallel()

	const value = "afakt_wt_examplePayload-123_"

	line := "  " + value + "\r\n"
	little, big := wide(binary.LittleEndian, line), wide(binary.BigEndian, line)

	for name, content := range map[string]string{
		"plain":           line,
		"UTF-8 BOM":       "\xef\xbb\xbf" + line,
		"UTF-16 LE":       little,
		"UTF-16 BE":       big,
		"UTF-16 LE tight": wide(binary.LittleEndian, value),
	} {
		got, err := tokeninput.ReadStdin(strings.NewReader(content))
		if err != nil || got != value {
			t.Errorf("%s stdin: got (%q, %v)", name, got, err)
		}

		path := filepath.Join(t.TempDir(), "token.txt")

		err = os.WriteFile(path, []byte(content), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		got, err = tokeninput.ReadFile(path)
		if err != nil || got != value {
			t.Errorf("%s file: got (%q, %v)", name, got, err)
		}
	}

	for name, broken := range map[string]string{
		"odd bytes":        little + "x",
		"dangling high LE": little + "\x00\xd8",
		"dangling low BE":  big + "\xdc\x00",
	} {
		got, err := tokeninput.ReadStdin(strings.NewReader(broken))
		if got != "" || !errors.Is(err, tokeninput.ErrInvalidUTF16) {
			t.Errorf("%s: got (%q, %v)", name, got, err)
		}
	}
}

func TestReadLimitsAndErrors(t *testing.T) {
	t.Parallel()

	// Input is capped at 64 KiB.
	long := strings.Repeat("a", tokeninput.Limit+100)

	got, err := tokeninput.ReadStdin(strings.NewReader(long))
	if err != nil || len(got) != tokeninput.Limit {
		t.Errorf("limit stdin: len=%d, err=%v", len(got), err)
	}

	_, err = tokeninput.ReadStdin(iotest.ErrReader(io.ErrUnexpectedEOF))
	if code, _ := cli.ErrorCode(err); code != "stdin-unreadable" {
		t.Errorf("stdin error: got %v", err)
	}

	// Missing file error omits the path, which can be a secret token.
	missingPath := "afakt_wt_madeUpValue123"

	_, err = tokeninput.ReadFile(missingPath)
	if code, _ := cli.ErrorCode(err); code != "token-file-unreadable" ||
		strings.Contains(err.Error(), missingPath) {
		t.Errorf("file error: got %v", err)
	}
}

func TestRedact(t *testing.T) {
	t.Parallel()

	const (
		prefix      = "afakt_wt_"
		otherPrefix = "other_pfx_"
		token       = prefix + "abcDEF_012-345"
		otherToken  = otherPrefix + "xyz987"
	)

	for name, test := range map[string]struct {
		prefix, in, want string
	}{
		"replaces token":       {prefix, "flag --yes=" + token + " failed", "flag --yes=[secret] failed"},
		"multiple tokens":      {prefix, token + " and " + token, "[secret] and [secret]"},
		"keeps bare prefix":    {prefix, "must start with " + prefix + "!", "must start with " + prefix + "!"},
		"leaves other prefix":  {prefix, "got " + otherToken, "got " + otherToken},
		"redacts other prefix": {otherPrefix, "got " + otherToken, "got [secret]"},
		"empty prefix":         {"", "got " + token, "got " + token},
	} {
		got := tokeninput.Redact(test.prefix, test.in)
		if got != test.want {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}
