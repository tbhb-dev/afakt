// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faultsgen writes the Go declarations of the faults that a module lists. The
// build runs it for each fault_declarations, as afakt-dev gen-faults.
package faultsgen

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	usage    = 2     // The exit status for arguments that don't parse.
	fileMode = 0o600 // The mode of the file that Main makes.
)

var (
	errFrontmatter = errors.New("no frontmatter")
	errName        = errors.New("the file name isn't lowercase words with hyphens")
	errStatus      = errors.New("no x-afakt-fault-status")
	errType        = errors.New("the type isn't Fault")
	errRetired     = errors.New("the fault is retired, so no module can list it")
	errList        = errors.New("write the IDs as strings in the call of fault_declarations")
	errTwoModules  = errors.New("a fault has one module")
)

var (
	frontmatter = regexp.MustCompile(`(?s)\A---\n(.*?\n)---\n`)
	namePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	// The tokens of a BUILD file, with comments and strings each as one.
	token = regexp.MustCompile(
		`#[^\n]*|"""(?s:.*?)"""|'''(?s:.*?)'''|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|\w+|\S`,
	)
	// The ids list of a call, in the tokens of a file without its comments.
	idList = regexp.MustCompile(`(?:^| )fault_declarations \( [^()]*?\bids = \[([^\]]*)\]`)
)

// arguments says what to write, and from which files.
type arguments struct {
	out    string   // The Go file to write.
	own    string   // The BUILD file with the list.
	pages  []string // The page of each listed fault.
	others []string // The BUILD files of the other faults folders.
}

// Main writes the Go file that args describe. It returns the exit status.
func Main(args []string, stderr io.Writer) int {
	var parsed arguments

	flags := flag.NewFlagSet("gen-faults", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&parsed.out, "out", "", "the Go file to write")
	flags.StringVar(&parsed.own, "own", "", "the BUILD file with the list")
	flags.Func("page", "the page of a listed fault, once for each", func(page string) error {
		parsed.pages = append(parsed.pages, page)

		return nil
	})

	err := flags.Parse(args)
	if err != nil {
		return usage
	}

	parsed.others = flags.Args()

	err = generate(parsed)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gen-faults:", err)

		return 1
	}

	return 0
}

func generate(args arguments) error {
	names := make([]string, 0, len(args.pages))

	for _, page := range args.pages {
		err := check(page)
		if err != nil {
			return fmt.Errorf("%s: %w", page, err)
		}

		names = append(names, nameOf(page))
	}

	slices.Sort(names)

	err := checkLists(args, names)
	if err != nil {
		return err
	}

	data, err := format.Source(source(path.Dir(filepath.ToSlash(args.own)), names))
	if err != nil {
		return fmt.Errorf("format %s: %w", args.out, err)
	}

	err = os.WriteFile(args.out, data, fileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", args.out, err)
	}

	return nil
}

// checkLists fails if another module lists one of names. It can tell that only from the
// text of the BUILD files, so it also fails if the own text doesn't list exactly names.
func checkLists(args arguments, names []string) error {
	own, err := listed(args.own)
	if err != nil {
		return err
	}

	slices.Sort(own)

	if !slices.Equal(own, names) {
		return fmt.Errorf("%s: %w", args.own, errList)
	}

	for _, other := range args.others {
		// A test's folders are apart from afakt's modules.
		if testTree(other) != testTree(args.own) {
			continue
		}

		theirs, err := listed(other)
		if err != nil {
			return err
		}

		for _, name := range names {
			if slices.Contains(theirs, name) {
				return fmt.Errorf(
					"%s and %s both list %s: %w", args.own, other, name, errTwoModules,
				)
			}
		}
	}

	return nil
}

// testTree returns the testdata folder that file is in, or nothing.
func testTree(file string) string {
	before, _, found := strings.Cut(filepath.ToSlash(file), "/testdata/")
	if !found {
		return ""
	}

	return before
}

// listed returns the strings of each ids list in a call of fault_declarations in file.
func listed(file string) ([]string, error) {
	data, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}

	code := slices.DeleteFunc(token.FindAllString(string(data), -1), func(text string) bool {
		return strings.HasPrefix(text, "#")
	})

	var ids []string

	for _, list := range idList.FindAllStringSubmatch(strings.Join(code, " "), -1) {
		for text := range strings.FieldsSeq(list[1]) {
			if text != "," {
				ids = append(ids, strings.Trim(text, `"'`))
			}
		}
	}

	return ids, nil
}

// source returns the Go file for the folder that lists names, not yet formatted.
func source(folder string, names []string) []byte {
	var file, all bytes.Buffer

	file.WriteString("// Code generated by afakt-dev gen-faults. DO NOT EDIT.\n\n")
	fmt.Fprintf(&file, "// Package faults declares the faults of %s.\npackage faults\n\n", folder)
	file.WriteString("import \"go.tbhb.dev/afakt/internal/platform/faults\"\n\n")
	file.WriteString("// The faults that BUILD.bazel lists.\nvar (\n")

	for _, name := range names {
		fmt.Fprintf(&file, "%s = faults.Declare(%q)\n", identifier(name), name)
		fmt.Fprintf(&all, "%s,\n", identifier(name))
	}

	file.WriteString(")\n\n// All returns each fault of this package.\n")
	fmt.Fprintf(
		&file,
		"func All() []faults.Fault {\nreturn []faults.Fault{\n%s}\n}\n",
		all.String(),
	)

	return file.Bytes()
}

func nameOf(page string) string { return strings.TrimSuffix(filepath.Base(page), ".md") }

// check refuses a page that isn't a complete page of a fault that isn't retired.
func check(page string) error {
	if !namePattern.MatchString(nameOf(page)) {
		return errName
	}

	data, err := os.ReadFile(filepath.Clean(page))
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	match := frontmatter.FindSubmatch(data)
	if match == nil {
		return errFrontmatter
	}

	var fields map[string]any

	err = yaml.Unmarshal(match[1], &fields)

	status, _ := fields["x-afakt-fault-status"].(string)

	switch {
	case err != nil:
		return fmt.Errorf("parse the frontmatter: %w", err)
	case fields["type"] != "Fault":
		return errType
	case status == "":
		return errStatus
	case status == "retired":
		return errRetired
	}

	return nil
}

// identifier is a fault's name in camel case.
func identifier(name string) string {
	var out strings.Builder

	for word := range strings.SplitSeq(name, "-") {
		switch word {
		case "nats":
			out.WriteString("NATS")
		case "postgresql":
			out.WriteString("PostgreSQL")
		default:
			out.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}

	return out.String()
}
