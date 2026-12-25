// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command report turns golangci-lint's JSON output into a findings report:
// one `path:line:col: text (linter)` line per issue, sorted, with paths
// relative to the working directory. An empty report means a clean run.
//
// A run that did not finish (an exit status other than 0 or 1, or an error
// in the JSON) is a finding too, so a broken config or a load failure fails
// the test instead of passing as "no issues".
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
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// reportMode keeps the report from other users until Bazel takes it over.
const reportMode = 0o600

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

	var lines []string

	doc, why := load(in, exit)
	if why != "" {
		lines = append(lines, incomplete(why, log))
	}

	for _, found := range doc.Issues {
		if line := describe(found, base, log); line != "" {
			lines = append(lines, line)
		}
	}

	sort.Strings(lines)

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

// load reads golangci-lint's output. The string says why the run did not
// complete, and is empty if it did.
func load(in string, exit int) (output, string) {
	var doc output

	data, err := os.ReadFile(in)

	switch {
	case exit != 0 && exit != 1:
		return doc, fmt.Sprintf("exit status %d", exit)
	case err != nil:
		return doc, err.Error()
	}

	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, fmt.Sprintf("unreadable JSON output: %v", err)
	}

	return doc, doc.Report.Error
}

// incomplete is the finding for a run that did not complete.
func incomplete(why, log string) string {
	msg := "golangci-lint did not complete: " + why

	if log != "" {
		if data, err := os.ReadFile(log); err == nil && len(data) > 0 {
			msg += "\n" + strings.TrimRight(string(data), "\n")
		}
	}

	return msg
}

// describe is the report's line for an issue, or nothing for one to drop.
func describe(found issue, base, log string) string {
	path := found.Pos.Filename
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}

	rel, err := filepath.Rel(base, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		if found.FromLinter == "typecheck" {
			return incomplete(fmt.Sprintf("a dependency did not type-check: %s:%d:%d: %s",
				path, found.Pos.Line, found.Pos.Column, found.Text), log)
		}

		return ""
	}

	return fmt.Sprintf("%s:%d:%d: %s (%s)",
		filepath.ToSlash(rel), found.Pos.Line, found.Pos.Column, found.Text, found.FromLinter)
}
