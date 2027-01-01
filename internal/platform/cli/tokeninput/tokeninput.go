// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package tokeninput reads a pasted string from standard input or a file, handles
// Windows PowerShell byte order marks, and removes prefixed strings from error text.
package tokeninput

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	// Limit is more than a pasted string can have, with white space around it.
	Limit = 64 << 10

	// The byte order marks, which say how the text after them is encoded.
	markUTF8   = "\xef\xbb\xbf"
	markLittle = "\xff\xfe" // UTF-16.
	markBig    = "\xfe\xff" // UTF-16.

	unitSize = 2 // The bytes of a unit of UTF-16.
	mask     = "[secret]"
)

// ErrInvalidUTF16 reports input that starts with a UTF-16 byte order mark and isn't
// valid UTF-16.
var ErrInvalidUTF16 = errors.New("input starts as UTF-16 and isn't")

// The errortype analyzer needs this to know how fs.PathError is used.
var _ error = (*fs.PathError)(nil)

// ReadStdin reads up to [Limit] bytes from in, strips any byte order mark (decoding
// UTF-16 when marked), and trims surrounding white space.
func ReadStdin(in io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(in, Limit))
	if err != nil {
		return "", cli.NewCodeError("stdin-unreadable", "Can't read standard input.")
	}

	return Unmarked(data)
}

// ReadFile reads up to [Limit] bytes from path, strips any byte order mark (decoding
// UTF-16 when marked), and trims surrounding white space. Failure messages omit path,
// which can be the string itself if a caller swaps flags.
func ReadFile(path string) (string, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", fileError(err)
	}

	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, Limit))
	if err != nil {
		return "", fileError(err)
	}

	return Unmarked(data)
}

// Unmarked returns the text of data without surrounding white space. Windows
// PowerShell 5.1 writes files with a byte order mark, and with > in UTF-16. The mark
// goes, and UTF-16 becomes UTF-8. Text without a mark stays as it is.
func Unmarked(data []byte) (string, error) {
	var order binary.ByteOrder

	switch {
	case bytes.HasPrefix(data, []byte(markLittle)):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte(markBig)):
		order = binary.BigEndian
	default:
		return strings.TrimSpace(strings.TrimPrefix(string(data), markUTF8)), nil
	}

	data = data[len(markLittle):]
	units := make([]uint16, len(data)/unitSize)

	for i := range units {
		units[i] = order.Uint16(data[unitSize*i:])
	}

	// Decode puts [utf8.RuneError] for half of a pair, and no string has that.
	chars := utf16.Decode(units)
	if len(data)%unitSize != 0 || slices.Contains(chars, utf8.RuneError) {
		return "", ErrInvalidUTF16
	}

	return strings.TrimSpace(string(chars)), nil
}

// Redact replaces every base64url token starting with prefix in message with [secret].
func Redact(prefix, message string) string {
	if prefix == "" {
		return message
	}

	var out strings.Builder

	for {
		index := strings.Index(message, prefix)
		if index < 0 {
			out.WriteString(message)

			return out.String()
		}

		end := index + len(prefix)
		for end < len(message) && isTokenChar(message[end]) {
			end++
		}

		if end == index+len(prefix) {
			out.WriteString(message[:end])
			message = message[end:]

			continue
		}

		out.WriteString(message[:index])
		out.WriteString(mask)

		message = message[end:]
	}
}

func isTokenChar(char byte) bool {
	return char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' ||
		char >= '0' && char <= '9' || char == '-' || char == '_'
}

func fileError(err error) error {
	// Without the path, which is the string if somebody took one flag for the other.
	reason := "it can't be read"
	if failure, ok := errors.AsType[*fs.PathError](err); ok {
		reason = failure.Err.Error()
	}

	return cli.NewCodeError("token-file-unreadable",
		"Can't read the file of --token-file: "+reason+".")
}
