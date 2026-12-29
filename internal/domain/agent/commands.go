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

const (
	maxCommandList = 8 << 10
	git            = "git"
)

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

// Allows checks a call and any program it runs. For a shell, script checks the
// fixed text with the same list and remembers whether xargs supplies arguments.
func Allows(
	list []AllowedCommand,
	call []string,
	viaXargs bool,
	script func(string, bool) bool,
) bool {
	for len(call) > 0 {
		if call[0] == git {
			call = gitCall(call[1:], viaXargs)
			if call == nil {
				return false
			}
		}

		length, refused := match(list, call)
		if length > 0 {
			return permitted(call[length:], refused, viaXargs)
		}

		switch call[0] {
		case "command":
			call = program(call[1:])
		case "env":
			call = environment(call[1:])
		case "sh", "bash":
			return shellAllows(call[1:], viaXargs, script)
		case "xargs":
			call, viaXargs = xargs(call[1:]), true
		default:
			return false
		}
	}

	return false
}

func match(list []AllowedCommand, call []string) (int, []string) {
	longest, refused := 0, []string{}

	for _, entry := range list {
		words := strings.Split(entry.Command, " ")
		if len(words) > longest && slices.Equal(words, call[:min(len(words), len(call))]) {
			longest, refused = len(words), entry.RefusedOptions
		}
	}

	return longest, refused
}

func permitted(args, refused []string, viaXargs bool) bool {
	if viaXargs && len(refused) > 0 {
		return false
	}

	return !slices.ContainsFunc(args, func(word string) bool {
		return slices.ContainsFunc(refused, func(opt string) bool { return couldBe(word, opt) })
	})
}

func gitCall(args []string, viaXargs bool) []string {
	for len(args) > 0 {
		switch args[0] {
		case "--no-pager", "-P", "-p", "--paginate", "--no-optional-locks", "--literal-pathspecs":
			args = args[1:]
		case "-C":
			if len(args) < 2 || strings.Contains(args[1], Unfixed) {
				return nil
			}

			args = args[2:]
		default:
			if args[0] == "" || strings.HasPrefix(args[0], "-") ||
				strings.Contains(args[0], Unfixed) {
				return nil
			}

			return slices.Concat([]string{git}, args)
		}
	}

	if viaXargs {
		return nil
	}

	return []string{git}
}

func program(args []string) []string {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return nil
	}

	return args
}

var (
	envName    = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)
	shellFlags = regexp.MustCompile(`^-[euxloc]+$`)
	xargsFlags = regexp.MustCompile(`^(-[0rt]+|--null|--no-run-if-empty)$`)
	xargsValue = regexp.MustCompile(`^-[nIPLd]`)
)

func environment(args []string) []string {
	for len(args) > 0 {
		switch args[0] {
		case "-i":
			args = args[1:]
		case "-u":
			if len(args) < 2 || !envName.MatchString(args[1]) {
				return nil
			}

			args = args[2:]
		default:
			return program(skipAssignments(args))
		}
	}

	return nil
}

func skipAssignments(args []string) []string {
	for i, word := range args {
		name, _, found := strings.Cut(word, "=")
		if !found {
			return args[i:]
		}

		if !envName.MatchString(name) || strings.Contains(word, Unfixed) {
			return nil
		}
	}

	return nil
}

func shellAllows(args []string, viaXargs bool, script func(string, bool) bool) bool {
	for len(args) > 0 && shellFlags.MatchString(args[0]) {
		flags := args[0]
		args = args[1:]

		for range strings.Count(flags, "o") {
			if len(args) == 0 || args[0] != "pipefail" {
				return false
			}

			args = args[1:]
		}

		if strings.Contains(flags, "c") && len(args) > 0 {
			text := args[0]

			return fixedText(text) && script(text, viaXargs)
		}
	}

	return false
}

// A shell can still take an option after -c, before its text.
func fixedText(text string) bool {
	return !strings.Contains(text, Unfixed) && !strings.HasPrefix(text, "-") &&
		!strings.HasPrefix(text, "+")
}

func xargs(args []string) []string {
	var placeholder string

	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		option := args[0]
		args = args[1:]

		if xargsFlags.MatchString(option) {
			continue
		}

		if !xargsValue.MatchString(option) {
			return nil
		}

		value := option[2:]
		if value == "" && len(args) > 0 {
			value, args = args[0], args[1:]
		}

		if value == "" || strings.Contains(value, Unfixed) {
			return nil
		}

		if option[1] == 'I' {
			placeholder = value
		}
	}

	return substitute(args, placeholder)
}

func substitute(args []string, placeholder string) []string {
	if placeholder != "" {
		args = slices.Clone(args)
		for i, word := range args {
			if strings.Contains(word, placeholder) {
				args[i] = Unfixed
			}
		}
	}

	return args
}

func couldBe(word, option string) bool {
	if word == option || strings.Contains(word, Unfixed) ||
		strings.HasPrefix(option, "--") && strings.HasPrefix(word, option+"=") {
		return true
	}

	return len(option) == len("-o") && strings.Contains(word, option[1:]) &&
		strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "--")
}
