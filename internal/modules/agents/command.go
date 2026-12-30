// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxCommandList = 8 << 10

var (
	errCommandList = errors.New("the list of allowed commands is missing or invalid")

	commandWords  = regexp.MustCompile(`^[^\p{Cc} ]+( [^\p{Cc} ]+)*$`)
	refusedOption = regexp.MustCompile(`^--?[^-=\p{Cc}][^=\p{Cc}]*$`)
)

// AllowedCommand permits the calls that start with the words of Command.
type AllowedCommand struct {
	Command        string   `json:"command"`
	RefusedOptions []string `json:"refusedOptions,omitzero"`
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
