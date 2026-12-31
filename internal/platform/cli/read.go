// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

// ModeError carries a command's output format to [Exit], so that a JSON read
// also reports its failure as JSON.
type ModeError struct {
	Err  error
	Mode OutputMode
}

func (e *ModeError) Error() string { return e.Err.Error() }
func (e *ModeError) Unwrap() error { return e.Err }

// StartDir returns the folder where somebody typed the command. bazelisk run
// starts a program in its runfiles folder, and gives that folder in a variable.
func StartDir(getenv func(string) string) string {
	return cmp.Or(getenv("BUILD_WORKING_DIRECTORY"), ".")
}

// Escape makes text from outside safe for a terminal: it spells out control,
// format and other unprintable characters.
func Escape(text string) string {
	quoted := strconv.Quote(text)

	return quoted[1 : len(quoted)-1]
}

// EscapeASCII is [Escape] for a name that has only ASCII, such as a host's. It also
// spells out every other character, because one can look like another.
func EscapeASCII(text string) string {
	quoted := strconv.QuoteToASCII(text)

	return quoted[1 : len(quoted)-1]
}

// WriteJSON writes value as one line of compact JSON that's safe for a terminal.
func WriteJSON(out io.Writer, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}

	var safe strings.Builder

	// The encoder leaves DEL, the C1 controls and format characters as they
	// are. They can only be inside a string, where an escape means the same.
	for _, char := range string(data) {
		if unicode.IsPrint(char) {
			safe.WriteRune(char)

			continue
		}

		for _, unit := range utf16.Encode([]rune{char}) {
			fmt.Fprintf(&safe, "\\u%04x", unit)
		}
	}

	_, err = fmt.Fprintln(out, safe.String())
	if err != nil {
		return fmt.Errorf("write JSON: %w", err)
	}

	return nil
}

// WriteBounded writes all items if their encoding fits into limit bytes, and
// otherwise as many whole items as fit. A limit of 0 means no limit.
//
// The function encode returns the complete output for the first shown items. It
// says that items are missing when shown is less than total. If not even that
// output without items fits, WriteBounded still writes it.
//
// WriteBounded finds the number of items by halving. So encode has to return the
// same bytes each time, and below total, more items must never take fewer bytes.
func WriteBounded(
	out io.Writer, total, limit int, encode func(shown int) ([]byte, error),
) error {
	data, err := encode(total)
	if err != nil {
		return err
	}

	if limit > 0 && len(data) > limit {
		shown := sort.Search(total-1, func(index int) bool {
			if err == nil {
				data, err = encode(index + 1)
			}

			return err != nil || len(data) > limit
		})

		if err == nil {
			data, err = encode(shown)
		}

		if err != nil {
			return err
		}
	}

	_, err = out.Write(data)

	return err
}

// Plural adds an s to a word unless the count is one.
func Plural(count int, word string) string {
	if count == 1 {
		return word
	}

	return word + "s"
}

// Age shows how long ago something happened, in its largest whole unit.
func Age(since time.Duration) string {
	const day = 24 * time.Hour

	since = max(since, 0)

	switch {
	case since < time.Minute:
		return fmt.Sprintf("%ds", since/time.Second)
	case since < time.Hour:
		return fmt.Sprintf("%dm", since/time.Minute)
	case since < day:
		return fmt.Sprintf("%dh", since/time.Hour)
	default:
		return fmt.Sprintf("%dd", since/day)
	}
}
