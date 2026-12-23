// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package prcoverage measures which Go lines the tests run, from the profiles
// that they wrote.
package prcoverage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Block is a run of lines that no test ran.
type Block struct {
	File        string
	First, Last int
}

// Skipped is a file that doesn't count, and why.
type Skipped struct{ File, Reason string }

// Package counts the lines of one directory that can run.
type Package struct {
	Dir               string
	Covered, Runnable int
}

// Report counts the measured lines that can run.
type Report struct {
	Covered, Runnable int
	Uncovered         []Block
	Skipped           []Skipped
	Packages          []Package
}

// vmOnly marks a package whose code runs only in a real VM, once, with a reason.
const vmOnly = "//coverage:vm-only"

var (
	errMark    = errors.New("mark a package once with " + vmOnly + " and a reason")
	errProfile = errors.New("invalid coverage profile line")
)

// ran maps a file's lines to whether any test ran them.
type ran map[string]map[int]bool

type measurement struct {
	ctx        context.Context //nolint:containedctx // One value lives for one Measure call.
	dir, head  string
	lines      ran
	marks      map[string]string
	report     Report
	byPackage  map[string]*Package
	exemptions map[string]bool
}

// Measure counts the Go lines that head adds or changes since it left base, in
// the Git repository at dir, or every line at head when base is empty. It reads
// each go.cover file under the profile directories.
func Measure(ctx context.Context, dir, base, head string, profiles []string) (Report, error) {
	run := &measurement{
		ctx: ctx, dir: dir, head: head, lines: ran{}, marks: map[string]string{},
		byPackage: map[string]*Package{},
	}

	changed, err := run.changed(base)
	if err != nil {
		return run.report, err
	}

	files := make([]string, 0, len(changed))

	for name := range changed {
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") &&
			!slices.Contains(strings.Split(name, "/"), "testdata") {
			files = append(files, name)
		}
	}

	slices.Sort(files)

	if err = run.prepare(base, files, profiles); err != nil {
		return run.report, err
	}

	for _, name := range files {
		if run.exemptions[name] {
			continue
		}

		if err = run.file(name, changed[name]); err != nil {
			return run.report, err
		}
	}

	for _, pkg := range run.byPackage {
		run.report.Packages = append(run.report.Packages, *pkg)
	}

	return run.report, nil
}

func (m *measurement) prepare(base string, files, profiles []string) error {
	module, err := m.git(nil, "show", m.head+":go.mod")
	if err != nil {
		return err
	}

	_, after, _ := strings.Cut(string(module), "module ")
	prefix, _, _ := strings.Cut(after, "\n")

	for _, root := range profiles {
		if err = m.read(root, strings.TrimSpace(prefix)+"/"); err != nil {
			return err
		}
	}

	m.exemptions, err = m.exempt(base, files)

	return err
}

// changed lists each file with the lines to measure. A nil set means all of them.
func (m *measurement) changed(base string) (map[string]map[int]bool, error) {
	found := map[string]map[int]bool{}

	if base == "" {
		out, err := m.git(nil, "ls-tree", "-r", "-z", "--name-only", m.head)
		if err != nil {
			return nil, err
		}

		for _, name := range split(out) {
			found[name] = nil
		}

		return found, nil
	}

	out, err := m.git(nil, "diff", "-M", "--unified=0", "--no-ext-diff", "--no-textconv",
		"--no-color", "--src-prefix=a/", "--dst-prefix=b/", base+"..."+m.head)
	if err != nil {
		return nil, err
	}

	header := false

	var added map[int]bool // The file that the hunks belong to.

	for line := range strings.Lines(string(out)) {
		line = strings.TrimRight(line, "\t\n")

		switch {
		case strings.HasPrefix(line, "diff --git "):
			added, header = nil, true
		case header && strings.HasPrefix(line, "+++ b/"):
			added = map[int]bool{}
			found[strings.TrimPrefix(line, "+++ b/")] = added
		case strings.HasPrefix(line, "@@ ") && added != nil:
			header = false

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

	return found, nil
}

// exempt reads -pr-coverage from the base, so a pull request can't exempt its
// own files. Generated and vendored files come with their attribute.
func (m *measurement) exempt(base string, files []string) (map[string]bool, error) {
	found := map[string]bool{}
	if base == "" {
		base = m.head
	}

	for _, query := range [][]string{
		{"--source=" + base, "pr-coverage"},
		{"--source=" + m.head, "linguist-generated", "linguist-vendored"},
	} {
		out, err := m.git([]byte(strings.Join(files, "\x00")),
			"check-attr", append([]string{"--stdin", "-z"}, query...)...)
		if err != nil {
			return nil, err
		}

		// Each record is a path, an attribute, and a value.
		for record := range slices.Chunk(split(out), 3) { //nolint:mnd // As above.
			name, key, value := record[0], record[1], record[2]
			if key == "pr-coverage" && value == "unset" ||
				key != "pr-coverage" && (value == "set" || value == "true") {
				found[name] = true
			}
		}
	}

	return found, nil
}

// read adds up the profiles under root. A line ran if any test ran it.
func (m *measurement) read(root, prefix string) error {
	// bazel-testlogs is a symbolic link, which WalkDir doesn't follow.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("find profiles: %w", err)
	}

	err = filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() != "go.cover" {
			return err
		}

		content, err := os.ReadFile(name) //nolint:gosec // The caller names the directory.
		if err != nil {
			return fmt.Errorf("read profile: %w", err)
		}

		for line := range strings.Lines(string(content)) {
			if !strings.HasPrefix(line, "mode:") {
				if err = m.lines.add(strings.TrimPrefix(line, prefix)); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("read profiles: %w", err)
	}

	return nil
}

// add takes one block, "file:line.column,line.column statements count". The end
// is exclusive, so a block that ends in column 1 stops on the line before.
func (r ran) add(line string) error {
	name, block, found := strings.Cut(line, ":")

	var first, firstColumn, last, lastColumn, statements, count int

	_, err := fmt.Sscanf(block, "%d.%d,%d.%d %d %d",
		&first, &firstColumn, &last, &lastColumn, &statements, &count)
	if !found || err != nil {
		return fmt.Errorf("%w: %q", errProfile, line)
	}

	if lastColumn == 1 {
		last--
	}

	if r[name] == nil {
		r[name] = map[int]bool{}
	}

	for number := first; number <= last && statements > 0; number++ {
		r[name][number] = r[name][number] || count > 0
	}

	return nil
}

func (m *measurement) file(name string, only map[int]bool) error {
	content, err := m.git(nil, "show", m.head+":"+name)
	if err != nil {
		return err
	}

	files := token.NewFileSet()

	parsed, err := parser.ParseFile(files, name, content, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}

	if ast.IsGenerated(parsed) {
		return nil
	}

	lines, measured := m.lines[name]

	reason, err := m.skip(name, parsed.Name.Name, content, measured)
	if err != nil {
		return err
	}

	if reason != "" {
		m.report.Skipped = append(m.report.Skipped, Skipped{name, reason})

		return nil
	}

	code := codeLines(content)

	// No test links a file that has no profile, so none of its statements ran.
	if !measured {
		lines = map[int]bool{}

		ast.Inspect(parsed, func(node ast.Node) bool {
			statement, ok := node.(ast.Stmt)
			if _, block := node.(*ast.BlockStmt); ok && !block {
				for number := files.Position(statement.Pos()).Line; number <= files.Position(statement.End()).Line; number++ {
					lines[number] = false
				}
			}

			return true
		})
	}

	m.count(name, code, lines, only)

	return nil
}

func (m *measurement) count(name string, code, lines, only map[int]bool) {
	dir := path.Dir(name)
	if m.byPackage[dir] == nil {
		m.byPackage[dir] = &Package{Dir: dir}
	}

	var numbers []int

	for number := range lines {
		if code[number] {
			numbers = append(numbers, number)
		}
	}

	slices.Sort(numbers)

	open := false

	for _, number := range numbers {
		if only != nil && !only[number] || lines[number] {
			open = false
		}

		if only != nil && !only[number] {
			continue
		}

		m.report.Runnable++
		m.byPackage[dir].Runnable++

		switch {
		case lines[number]:
			m.report.Covered++
			m.byPackage[dir].Covered++
		case open:
			m.report.Uncovered[len(m.report.Uncovered)-1].Last = number
		default:
			m.report.Uncovered = append(m.report.Uncovered, Block{name, number, number})
			open = true
		}
	}
}

// skip says why a file doesn't count, or nothing.
func (m *measurement) skip(name, pkg string, content []byte, measured bool) (string, error) {
	if pkg == "main" {
		return "package main, which tests run as a built program", nil
	}

	if !measured {
		system := build.Default
		system.OpenFile = func(string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(content)), nil
		}

		built, err := system.MatchFile(path.Dir(name), path.Base(name))
		if err != nil {
			return "", fmt.Errorf("match %s: %w", name, err)
		}

		if !built {
			return "not built on " + system.GOOS + "/" + system.GOARCH, nil
		}
	}

	reason, err := m.mark(path.Dir(name))
	if err != nil || reason == "" {
		return "", err
	}

	return "runs only in a VM: " + reason, nil
}

// mark returns the reason that a package gives for running only in a VM.
func (m *measurement) mark(dir string) (string, error) {
	if reason, ok := m.marks[dir]; ok {
		return reason, nil
	}

	// git grep exits with 1 when it finds nothing.
	out, err := m.git(nil, "grep", "-h", "-e", "^"+vmOnly, m.head, "--",
		":(glob)"+dir+"/*.go", ":(exclude,glob)"+dir+"/*_test.go")

	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return "", err
	}

	reason := ""

	if len(out) > 0 {
		reason = strings.TrimSpace(strings.TrimPrefix(string(out), vmOnly))
		if reason == "" || strings.Contains(reason, "\n") {
			return "", fmt.Errorf("%s: %w", dir, errMark)
		}
	}

	m.marks[dir] = reason

	return reason, nil
}

// codeLines finds the lines with more than comments and punctuation.
func codeLines(content []byte) map[int]bool {
	files := token.NewFileSet()
	file := files.AddFile("", files.Base(), len(content))

	var source scanner.Scanner

	source.Init(file, content, nil, 0)

	found := map[int]bool{}

	for {
		position, kind, _ := source.Scan()

		switch kind {
		case token.EOF:
			return found
		case token.LBRACE, token.RBRACE, token.LPAREN, token.RPAREN, token.SEMICOLON, token.COMMA:
		default:
			found[file.Line(position)] = true
		}
	}
}

func (m *measurement) git(stdin []byte, command string, args ...string) ([]byte, error) {
	//nolint:gosec // Git gets each argument as it is, without a shell.
	cmd := exec.CommandContext(m.ctx, "git", append([]string{"-c", "core.quotePath=false", command}, args...)...)
	cmd.Dir = m.dir
	cmd.Stdin = bytes.NewReader(stdin)

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", command, err, bytes.TrimSpace(stderr.Bytes()))
	}

	return out, nil
}

func split(out []byte) []string {
	if len(out) == 0 {
		return nil
	}

	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
}
