// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverv1

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The API writes afakt's words as Kubernetes does, such as TimedOut for timed-out. Only
// the API does: the database, the domain, the logs and the commands keep the word.

// ErrValue reports a value that isn't written as the API writes one.
var ErrValue = errors.New("not a value of the API")

var (
	apiValue = regexp.MustCompile(`^(?:[A-Z][A-Za-z0-9]*)?$`)
	// A word starts at a capital after a small letter or a digit, and at the last capital
	// of an initialism that another word follows.
	wordStart = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	afterCaps = regexp.MustCompile(`([A-Z])([A-Z][a-z0-9])`)
)

// Value writes one of afakt's words as the API does. An empty word stays empty.
func Value[W ~string](word W) string {
	var value strings.Builder

	for part := range strings.SplitSeq(string(word), "-") {
		switch part {
		case "": // Only an empty word has an empty part.
		case "api", "id", "llm", "vm":
			value.WriteString(strings.ToUpper(part))
		default:
			value.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}

	return value.String()
}

// Word returns afakt's word for a value of the API. An empty value stays empty. Any other
// text that the API wouldn't write is an [ErrValue], which quotes it.
func Word[V ~string](value V) (string, error) {
	text := string(value)
	if !apiValue.MatchString(text) {
		return "", fmt.Errorf("%w: %.64q", ErrValue, text)
	}

	text = afterCaps.ReplaceAllString(wordStart.ReplaceAllString(text, "$1-$2"), "$1-$2")

	return strings.ToLower(text), nil
}
