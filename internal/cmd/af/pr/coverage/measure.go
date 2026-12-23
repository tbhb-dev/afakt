// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package coverage

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type report struct {
	Schema    string   `json:"schema_version"`
	Covered   int      `json:"covered_lines"`
	Runnable  int      `json:"runnable_lines"`
	Uncovered []string `json:"uncovered,omitempty"`
	Skipped   []string `json:"not_counted,omitempty"`
	Weakest   []string `json:"weakest_packages,omitempty"`

	packages map[string]tally
}

type tally struct{ covered, runnable int }

// lineSet maps a line to whether a test ran it.
type lineSet map[int]bool

// measure counts the Go lines that the checked-out tree adds or changes since it
// left base, or every line when base is empty.
func measure(ctx context.Context, base string, profiles []string) (report, error) {
	got := report{Schema: "v1", packages: map[string]tally{}}

	ran, err := readProfiles(profiles)
	if err != nil {
		return got, err
	}

	changed, err := changedLines(ctx, base)
	if err != nil || len(changed) == 0 {
		return got, err
	}

	names := slices.Sorted(maps.Keys(changed))

	// The attribute comes from the base, so a change can't exempt its own files.
	out, err := git(ctx, "check-attr", append([]string{
		"-z", "--source=" + cmp.Or(base, "HEAD"), "pr-coverage", "--",
	}, names...)...)
	if err != nil {
		return got, err
	}

	// Each record is a path, the attribute, and its value.
	fields := strings.Split(out, "\x00")

	for index, name := range names {
		if strings.HasSuffix(name, "_test.go") || strings.Contains("/"+name, "/testdata/") {
			continue
		}

		if fields[3*index+2] == "unset" {
			got.Skipped = append(got.Skipped, name+": -pr-coverage in .gitattributes")

			continue
		}

		if err = got.file(name, changed[name], ran[name]); err != nil {
			return got, err
		}
	}

	return got, nil
}

func git(ctx context.Context, command string, args ...string) (string, error) {
	args = append([]string{"-c", "core.quotePath=false", command}, args...)

	//nolint:gosec // Git gets each argument as it is, without a shell.
	out, err := exec.CommandContext(ctx, "git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", command, err)
	}

	return string(out), nil
}

// changedLines lists each Go file with its changed lines, or with nil for all.
func changedLines(ctx context.Context, base string) (map[string]lineSet, error) {
	found := map[string]lineSet{}
	paths := []string{"--", "*.go", ":(exclude)vendor/"}

	if base == "" {
		out, err := git(ctx, "ls-files", paths...)
		for name := range strings.Lines(out) {
			found[strings.TrimSuffix(name, "\n")] = nil
		}

		return found, err
	}

	out, err := git(ctx, "diff", append([]string{
		"--merge-base", base, "-M", "--unified=0",
		"--no-ext-diff", "--no-color", "--src-prefix=a/", "--dst-prefix=b/",
	}, paths...)...)

	var added lineSet // The file that the next hunks belong to.

	for line := range strings.Lines(out) {
		if name, ok := strings.CutPrefix(line, "+++ b/"); ok {
			added = lineSet{}
			found[strings.TrimRight(name, "\t\n")] = added
		} else if strings.HasPrefix(line, "diff --git ") {
			added = nil
		} else if strings.HasPrefix(line, "@@ ") && added != nil {
			// "@@ -a,b +first,count @@"; a count of one is left out.
			span := strings.TrimPrefix(strings.Fields(line)[2], "+")
			start, length, ranged := strings.Cut(span, ",")
			first, _ := strconv.Atoi(start)
			count := 1

			if ranged {
				count, _ = strconv.Atoi(length)
			}

			for number := first; number < first+count; number++ {
				added[number] = true
			}
		}
	}

	return found, err
}

// readProfiles adds up the go.cover files under the directories. A line ran if
// any test ran it.
func readProfiles(roots []string) (map[string]lineSet, error) {
	module, err := os.ReadFile("go.mod")
	if err != nil {
		return nil, fmt.Errorf("run this at the module's root: %w", err)
	}

	_, after, _ := strings.Cut(string(module), "module ")
	prefix, _, _ := strings.Cut(after, "\n")
	found := map[string]lineSet{}

	walk := func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() != "go.cover" {
			return err
		}

		content, err := os.ReadFile(name) //nolint:gosec // The caller names the directory.
		if err != nil {
			return fmt.Errorf("read profile: %w", err)
		}

		for line := range strings.Lines(string(content)) {
			if !strings.HasPrefix(line, "mode:") {
				if err = addBlock(found, strings.TrimPrefix(line, strings.TrimSpace(prefix)+"/")); err != nil {
					return err
				}
			}
		}

		return nil
	}

	for _, root := range roots {
		// bazel-testlogs is a symbolic link, which WalkDir doesn't follow.
		if root, err = filepath.EvalSymlinks(root); err == nil {
			err = filepath.WalkDir(root, walk)
		}

		if err != nil {
			return nil, fmt.Errorf("read profiles: %w", err)
		}
	}

	return found, nil
}

// addBlock takes "file:line.column,line.column statements count". The end is
// exclusive, so a block that ends in column 1 stops on the line before.
func addBlock(found map[string]lineSet, line string) error {
	name, block, _ := strings.Cut(line, ":")

	var first, column, last, end, statements, count int

	_, err := fmt.Sscanf(block, "%d.%d,%d.%d %d %d", &first, &column, &last, &end, &statements, &count)
	if err != nil {
		return fmt.Errorf("invalid profile line %q: %w", line, err)
	}

	if end == 1 {
		last--
	}

	if found[name] == nil {
		found[name] = lineSet{}
	}

	for number := first; number <= last && statements > 0; number++ {
		found[name][number] = found[name][number] || count > 0
	}

	return nil
}

func (r *report) file(name string, only, ran lineSet) error {
	content, err := os.ReadFile(name) //nolint:gosec // Git named the file.
	if err != nil {
		return fmt.Errorf("read source: %w", err)
	}

	files := token.NewFileSet()

	parsed, err := parser.ParseFile(files, name, content, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}

	switch {
	case ast.IsGenerated(parsed):
		return nil
	case parsed.Name.Name == "main":
		r.Skipped = append(r.Skipped, name+": package main, which tests run as a built program")

		return nil
	}

	// A file with no profile is one that no test links, or that isn't built here.
	if ran == nil {
		built, err := build.Default.MatchFile(path.Dir(name), path.Base(name))
		if err != nil {
			return fmt.Errorf("match %s: %w", name, err)
		}

		if !built {
			r.Skipped = append(r.Skipped, name+": not built on "+build.Default.GOOS+"/"+build.Default.GOARCH)

			return nil
		}

		ran = statementLines(files, parsed)
	}

	r.count(name, codeLines(content), only, ran)

	return nil
}

// statementLines marks every statement's lines as not run.
func statementLines(files *token.FileSet, parsed *ast.File) lineSet {
	found := lineSet{}

	ast.Inspect(parsed, func(node ast.Node) bool {
		statement, ok := node.(ast.Stmt)
		if _, block := node.(*ast.BlockStmt); ok && !block {
			for number := files.Position(statement.Pos()).Line; number <= files.Position(statement.End()).Line; number++ {
				found[number] = false
			}
		}

		return true
	})

	return found
}

// codeLines finds the lines with more than comments and punctuation.
func codeLines(content []byte) lineSet {
	file := token.NewFileSet().AddFile("", -1, len(content))

	var source scanner.Scanner

	source.Init(file, content, nil, 0)

	found := lineSet{}

	for position, kind, _ := source.Scan(); kind != token.EOF; position, kind, _ = source.Scan() {
		if !slices.Contains([]token.Token{
			token.LBRACE, token.RBRACE, token.LPAREN, token.RPAREN, token.SEMICOLON, token.COMMA,
		}, kind) {
			found[file.Line(position)] = true
		}
	}

	return found
}

// count adds a file's lines that can run, and its blocks that no test ran.
func (r *report) count(name string, code, only, ran lineSet) {
	first, last := 0, 0
	flush := func() {
		if first > 0 {
			r.Uncovered = append(r.Uncovered, fmt.Sprintf("%s:%d-%d", name, first, last))
		}

		first = 0
	}

	pkg := r.packages[path.Dir(name)]

	for _, number := range slices.Sorted(maps.Keys(ran)) {
		if !code[number] {
			continue
		}

		if only != nil && !only[number] {
			flush()

			continue
		}

		r.Runnable++
		pkg.runnable++

		if ran[number] {
			r.Covered++
			pkg.covered++

			flush()

			continue
		}

		first, last = cmp.Or(first, number), number
	}

	flush()

	r.packages[path.Dir(name)] = pkg
}

// weakest lists the packages with the smallest share of lines that ran.
func (r *report) weakest(limit int) []string {
	names := slices.DeleteFunc(slices.Sorted(maps.Keys(r.packages)), func(name string) bool {
		return r.packages[name].runnable == 0
	})

	// Compare the shares without division, then the lines missed.
	slices.SortStableFunc(names, func(a, b string) int {
		x, y := r.packages[a], r.packages[b]

		return cmp.Or(cmp.Compare(x.covered*y.runnable, y.covered*x.runnable),
			cmp.Compare(y.runnable-y.covered, x.runnable-x.covered))
	})

	found := []string{}

	for _, name := range names[:min(limit, len(names))] {
		got := r.packages[name]
		found = append(found, fmt.Sprintf("%s %d of %d (%d%%)", name, got.covered, got.runnable,
			share(got.covered, got.runnable)))
	}

	return found
}

func share(covered, runnable int) int {
	if runnable == 0 {
		return 100
	}

	return covered * 100 / runnable
}

// text is the report for people.
func (r *report) text() []byte {
	var out bytes.Buffer

	fmt.Fprintf(&out, "coverage %d of %d lines (%d%%)\n", r.Covered, r.Runnable, share(r.Covered, r.Runnable))

	for _, line := range r.Uncovered {
		fmt.Fprintln(&out, "uncovered", line)
	}

	for _, line := range r.Skipped {
		fmt.Fprintln(&out, "not counted", line)
	}

	for _, line := range r.Weakest {
		fmt.Fprintln(&out, "weak", line)
	}

	return out.Bytes()
}
