// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/forge"
)

// The limits, in bytes.
const maxKind, maxExternalID, maxName, maxAddress = 63, 64, 255, 2048

// field is one value that a rule checks.
type field struct {
	what  string
	valid bool
}

// check names the first wrong field, and never has a value.
func check(fields ...field) error {
	for _, part := range fields {
		if !part.valid {
			return invalid(part.what)
		}
	}

	return nil
}

func invalid(what string) error { return fmt.Errorf("%w: %s", forge.ErrInvalid, what) }

// isExternalID accepts an ID that a forge gave. A number with a leading zero
// would be a second ID for one record.
func isExternalID(value string) bool {
	number := value != "" && strings.Trim(value, "0123456789") == ""

	return value != "" && len(value) <= maxExternalID && isPrintable(value) &&
		!strings.Contains(value, "/") && (!number || value[0] != '0')
}

func isName(value string) bool {
	return value != "" && len(value) <= maxName && utf8.ValidString(value) &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

func isPrintable(value string) bool {
	return !strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r > '~' })
}
