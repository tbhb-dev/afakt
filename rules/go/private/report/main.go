// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command report turns golangci-lint's JSON output into a findings report:
// one `path:line:col: text (linter)` line per issue, sorted, with paths
// relative to the working directory. An empty report means a clean run.
//
// A run that did not finish (an exit status other than 0 or 1, or an error
// in the JSON) makes no report, and the command fails with golangci-lint's
// output. Bazel keeps the result of an action that succeeds, so a report of a
// crash would come back from the cache without another run.
//
// Only files under the base directory (the action's mirror of the main
// repository) are reported. A finding in a file outside it, an external
// dependency or the standard library, is dropped: it is not the
// repository's to fix. A typecheck error there is the exception: it means
// the dependency did not load, so everything that uses it was checked
// against an empty package, and the run counts as not completed.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// reportMode keeps the report from other users until Bazel takes it over.
const reportMode = 0o600

var errIncomplete = errors.New("golangci-lint did not complete")

type output struct {
	Issues []issue `json:"Issues"`
	Report struct {
		Error string `json:"Error"`
	} `json:"Report"`
}

type issue struct {
	FromLinter string `json:"FromLinter"`
	Text       string `json:"Text"`
	Pos        struct {
		Filename string `json:"Filename"`
		Line     int    `json:"Line"`
		Column   int    `json:"Column"`
	} `json:"Pos"`
}

func main() {
	in := flag.String("in", "", "golangci-lint JSON output")
	exit := flag.Int("exit", 0, "golangci-lint exit status")
	log := flag.String("log", "", "golangci-lint stdout and stderr, shown when the run failed")
	base := flag.String(
		"base",
		"",
		"directory reported paths are relative to; the working directory when empty",
	)
	out := flag.String("out", "", "report to write")

	flag.Parse()

	if err := run(*in, *exit, *log, *base, *out); err != nil {
		fmt.Fprintf(os.Stderr, "report: %v\n", err)
		os.Exit(1)
	}
}

func run(in string, exit int, log, base, out string) error {
	if base == "" {
		var err error
		if base, err = os.Getwd(); err != nil {
			return fmt.Errorf("find the working directory: %w", err)
		}
	}

	lines, err := findings(in, exit, base)
	if err != nil {
		return withLog(err, log)
	}

	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}

	if err := os.WriteFile(out, []byte(b.String()), reportMode); err != nil {
		return fmt.Errorf("write the report: %w", err)
	}

	return nil
}

// findings returns the report's lines, sorted.
func findings(in string, exit int, base string) ([]string, error) {
	doc, err := load(in, exit)
	if err != nil {
		return nil, err
	}

	var lines []string

	for _, found := range doc.Issues {
		line, err := describe(found, base)
		if err != nil {
			return nil, err
		}

		if line != "" {
			lines = append(lines, line)
		}
	}

	sort.Strings(lines)

	return lines, nil
}

// load reads golangci-lint's output, and fails if the run did not complete.
func load(in string, exit int) (output, error) {
	var doc output

	if exit != 0 && exit != 1 {
		return doc, fmt.Errorf("%w: exit status %d", errIncomplete, exit)
	}

	data, err := os.ReadFile(in)
	if err != nil {
		return doc, fmt.Errorf("%w: %w", errIncomplete, err)
	}

	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, fmt.Errorf("%w: unreadable JSON output: %w", errIncomplete, err)
	}

	if doc.Report.Error != "" {
		return doc, fmt.Errorf("%w: %s", errIncomplete, doc.Report.Error)
	}

	return doc, nil
}

// withLog adds golangci-lint's own output to the reason why it did not complete.
func withLog(why error, log string) error {
	data, err := os.ReadFile(log)
	if err != nil || len(data) == 0 {
		return why
	}

	return fmt.Errorf("%w\n%s", why, strings.TrimRight(string(data), "\n"))
}

// describe is the report's line for an issue, or nothing for one to drop.
func describe(found issue, base string) (string, error) {
	path := found.Pos.Filename
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}

	rel, err := filepath.Rel(base, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		if found.FromLinter == "typecheck" {
			return "", fmt.Errorf("%w: a dependency did not type-check: %s:%d:%d: %s",
				errIncomplete, path, found.Pos.Line, found.Pos.Column, found.Text)
		}

		return "", nil
	}

	return fmt.Sprintf("%s:%d:%d: %s (%s)",
		filepath.ToSlash(rel), found.Pos.Line, found.Pos.Column, found.Text, found.FromLinter), nil
}
