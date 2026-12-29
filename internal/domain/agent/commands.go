// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Unfixed stands in a word for a part whose value isn't in the text, such as a
// variable. No entry can have it.
const Unfixed = "\x00"

const maxCommandList = 8 << 10

var (
	errCommandList = errors.New("the list of allowed commands is missing or invalid")

	commandWords  = regexp.MustCompile(`^[^\p{Cc} ]+( [^\p{Cc} ]+)*$`)
	refusedOption = regexp.MustCompile(`^--?[^-=\p{Cc}][^=\p{Cc}]*$`)
)

// AllowedCommand permits the calls that start with the words of Command.
type AllowedCommand struct {
	Command        string   `json:"command"`
	RefusedOptions []string `json:"refused_options"` //nolint:tagliatelle // The API has snake_case fields.
}

// ParseAllowedCommands reads the JSON list of a launch. An empty list allows nothing.
func ParseAllowedCommands(text string) ([]AllowedCommand, error) {
	var list []AllowedCommand

	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()

	// Valid refuses text after the list, which the decoder leaves alone.
	if len(text) > maxCommandList || !utf8.ValidString(text) || !json.Valid([]byte(text)) ||
		decoder.Decode(&list) != nil || list == nil {
		return nil, errCommandList
	}

	seen := map[string]bool{}
	for _, entry := range list {
		if seen[entry.Command] || !commandWords.MatchString(entry.Command) ||
			slices.ContainsFunc(entry.RefusedOptions, func(option string) bool {
				return !refusedOption.MatchString(option)
			}) {
			return nil, errCommandList
		}

		seen[entry.Command] = true
	}

	return list, nil
}

// Allows reports whether the entry with the most matching words permits the call.
func Allows(list []AllowedCommand, call []string) bool {
	// An option before the subcommand can make Git run another program.
	if len(call) > 1 && call[0] == "git" &&
		(strings.HasPrefix(call[1], "-") || strings.Contains(call[1], Unfixed)) {
		return false
	}

	var refused []string

	longest := 0

	for _, entry := range list {
		words := strings.Split(entry.Command, " ")
		if len(words) > longest && slices.Equal(words, call[:min(len(words), len(call))]) {
			longest, refused = len(words), entry.RefusedOptions
		}
	}

	for _, word := range call[longest:] {
		if slices.ContainsFunc(refused, func(option string) bool { return couldBe(word, option) }) {
			return false
		}
	}

	return longest > 0
}

func couldBe(word, option string) bool {
	if word == option || strings.Contains(word, Unfixed) {
		return true
	}

	if strings.HasPrefix(option, "--") {
		return strings.HasPrefix(word, option+"=")
	}

	return len(option) == len("-o") && strings.HasPrefix(word, "-") &&
		!strings.HasPrefix(word, "--") &&
		strings.Contains(word, option[1:])
}
