// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"strings"
	"unicode"
)

// Piece is the part of a page's text that comes from one field.
type Piece struct {
	Key     string `json:"key"`     // The name of the field, with a dot before each nested one.
	Before  string `json:"before"`  // Comes before the value.
	Between string `json:"between"` // Joins the values of a list.
	After   string `json:"after"`   // Comes after the value.
	Bare    string `json:"bare"`    // The value that gets no Before.
}

// Text joins the pieces whose fields have a value. It starts with a capital
// letter if it starts with a Before, and never changes a value.
// The site has the same rules in docs/src/records/text.ts.
func (p *Page) Text(pieces []Piece) string {
	var text strings.Builder

	for _, piece := range pieces {
		value := p.words(piece.Key, piece.Between)
		if value == "" {
			continue
		}

		before := piece.Before
		if value == piece.Bare {
			before = ""
		}

		if text.Len() == 0 {
			before = capital(before)
		}

		text.WriteString(before + value + piece.After)
	}

	return text.String()
}

// words reads a string, or joins the strings of a list with between.
func (p *Page) words(key, between string) string {
	var value any = p.Data

	for name := range strings.SplitSeq(key, ".") {
		fields, _ := value.(map[string]any)
		value = fields[name]
	}

	if word, ok := value.(string); ok {
		return word
	}

	values, _ := value.([]any)

	return strings.Join(stringsIn(values), between)
}

func capital(text string) string {
	letters := []rune(text)
	if len(letters) > 0 {
		letters[0] = unicode.ToUpper(letters[0])
	}

	return string(letters)
}
