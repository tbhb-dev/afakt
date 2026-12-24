// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package coverage

import (
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
)

// module prefixes the files in a profile, and a diff of every line starts from
// emptyTree.
const module, emptyTree = "go.tbhb.dev/afakt/", "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

//nolint:tagliatelle // The keys are spelled as af pr size spells its own.
type report struct {
	Schema   string   `json:"schema_version"`
	Covered  int      `json:"covered_lines"`
	Runnable int      `json:"runnable_lines"`
	Details  []string `json:"details"`

	packages map[string]struct{ covered, runnable int }
}

// lineSet maps a line to whether a test ran it.
type lineSet map[int]bool

// measure counts the Go lines that the checked-out tree adds or changes since it
// left base, or every line when base is empty.
func measure(ctx context.Context, base, profile string) (report, error) {
	//nolint:exhaustruct_v5 // The counts start at zero.
	got := report{Schema: "v1", packages: map[string]struct{ covered, runnable int }{}}

	ran, err := readProfile(profile)
	if err != nil {
		return got, err
	}

	from, source := []string{"--merge-base", base}, base
	if base == "" {
		from, source = []string{emptyTree}, "HEAD"
	}

	changed, err := changedLines(ctx, from)
	if err != nil || len(changed) == 0 {
		return got, err
	}

	names := slices.Sorted(maps.Keys(changed))

	// The attribute comes from the base, so a change can't exempt its own files.
	out, err := git(ctx, "check-attr", append([]string{
		"-z", "--source=" + source, "pr-coverage", "--",
	}, names...)...)
	if err != nil {
		return got, err
	}

	// Each record is a path, the attribute, and its value.
	fields := strings.Split(out, "\x00")

	for index, name := range names {
		err = got.file(name, fields[3*index+2] == "unset", changed[name], ran[name])
		if err != nil {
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

// changedLines lists each Go file with the lines that the diff adds.
func changedLines(ctx context.Context, from []string) (map[string]lineSet, error) {
	found := map[string]lineSet{}

	out, err := git(ctx, "diff", append(from, "-M", "--unified=0", "--no-ext-diff", "--no-color",
		"--src-prefix=a/", "--dst-prefix=b/", "--", "*.go", ":(exclude)vendor/",
		":(exclude,glob)**/*_test.go", ":(exclude,glob)**/testdata/**")...)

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
			start, length, _ := strings.Cut(span, ",")
			first, _ := strconv.Atoi(start)
			count, _ := strconv.Atoi(cmp.Or(length, "1"))

			for number := first; number < first+count; number++ {
				added[number] = true
			}
		}
	}

	return found, err
}

// readProfile adds up the go.cover files of the tests, joined into one. A line
// ran if any test ran it.
func readProfile(profile string) (map[string]lineSet, error) {
	content, err := os.ReadFile(profile) //nolint:gosec // The caller names the profile.
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}

	found := map[string]lineSet{}

	for line := range strings.Lines(string(content)) {
		if strings.HasPrefix(line, "mode:") {
			continue
		}

		err = addBlock(found, strings.TrimPrefix(line, module))
		if err != nil {
			return nil, err
		}
	}

	return found, nil
}

// addBlock takes "file:line.column,line.column statements count". The end is
// exclusive, so a block that ends in column 1 stops on the line before.
func addBlock(found map[string]lineSet, line string) error {
	name, block, _ := strings.Cut(line, ":")

	var first, column, last, end, statements, count int

	const format = "%d.%d,%d.%d %d %d"

	_, err := fmt.Sscanf(block, format, &first, &column, &last, &end, &statements, &count)
	if err != nil {
		return fmt.Errorf("invalid profile line %q: %w", line, err)
	}

	if found[name] == nil {
		found[name] = lineSet{}
	}

	for number := first; (number < last || number == last && end > 1) && statements > 0; number++ {
		found[name][number] = found[name][number] || count > 0
	}

	return nil
}

// file counts one file, or checks only its markers when the file is exempt.
func (r *report) file(name string, exempt bool, only, ran lineSet) error {
	content, err := os.ReadFile(name) //nolint:gosec // Git named the file.
	if err != nil {
		return fmt.Errorf("read source: %w", err)
	}

	files := token.NewFileSet()

	parsed, err := parser.ParseFile(files, name, content, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}

	if ast.IsGenerated(parsed) {
		return nil
	}

	code := codeLines(content)

	marked, err := r.ignored(name, files, parsed, code, only)
	if err != nil {
		return err
	}

	switch {
	case exempt:
		r.skip(name, "-pr-coverage in .gitattributes")

		return nil
	case parsed.Name.Name == "main":
		r.skip(name, "package main, which tests run as a built program")

		return nil
	}

	// A file with no profile is one that no test links, or that isn't built here.
	if ran == nil {
		reason, err := unbuilt(name)
		if err != nil {
			return err
		}

		if reason != "" {
			r.skip(name, reason)

			return nil
		}

		ran = statementLines(files, parsed)
	}

	maps.DeleteFunc(only, func(number int, _ bool) bool { return marked[number] })
	r.count(name, code, only, ran)

	return nil
}

// unbuilt says why Bazel's tests don't build a file here, or nothing if they do.
func unbuilt(name string) (string, error) {
	target := build.Default
	reason := "not built on " + target.GOOS + "/" + target.GOARCH

	// .bazelrc turns cgo off for tests on macOS.
	if target.GOOS == "darwin" {
		target.CgoEnabled = false
		reason += " without cgo"
	}

	built, err := target.MatchFile(path.Dir(name), path.Base(name))
	if err != nil {
		return "", fmt.Errorf("match %s: %w", name, err)
	}

	if built {
		return "", nil
	}

	return reason, nil
}

// statementLines marks every statement's lines as not run.
func statementLines(files *token.FileSet, parsed *ast.File) lineSet {
	found := lineSet{}

	ast.Inspect(parsed, func(node ast.Node) bool {
		statement, ok := node.(ast.Stmt)
		if _, block := node.(*ast.BlockStmt); ok && !block {
			first := files.Position(statement.Pos()).Line
			last := files.Position(statement.End()).Line

			for number := first; number <= last; number++ {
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
			r.Details = append(r.Details, fmt.Sprintf("uncovered %s:%d-%d", name, first, last))
		}

		first = 0
	}

	pkg := r.packages[path.Dir(name)]

	for _, number := range slices.Sorted(maps.Keys(ran)) {
		if !code[number] {
			continue
		}

		if !only[number] {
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

func (r *report) skip(name, reason string) {
	r.Details = append(r.Details, "not counted "+name+": "+reason)
}

// shares lists each package by its share of lines that ran.
func (r *report) shares() []string {
	found := []string{}

	for _, name := range slices.Sorted(maps.Keys(r.packages)) {
		if got := r.packages[name]; got.runnable > 0 {
			found = append(found, fmt.Sprintf("%3d%% %d of %d %s",
				share(got.covered, got.runnable), got.covered, got.runnable, name))
		}
	}

	return found
}

func share(covered, runnable int) int {
	if runnable == 0 {
		return 100 //nolint:mnd // A percentage.
	}

	return covered * 100 / runnable
}

// text is the report for people.
func (r *report) text() string {
	return fmt.Sprintf("coverage %d of %d lines (%d%%)\n%s", r.Covered, r.Runnable,
		share(r.Covered, r.Runnable), strings.Join(append(r.Details, ""), "\n"))
}
