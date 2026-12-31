// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package apigen is the apigen command, which the Bazel rules run.
package apigen

import (
	"bytes"
	"encoding/json/jsontext"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/ast/astutil"

	"go.tbhb.dev/afakt/internal/apigen"
)

const (
	usage    = 2     // The exit status for arguments that don't parse.
	fileMode = 0o600 // The mode of a file that save makes.
)

// Main writes the published schema and the OpenAPI document of one folder, bundles a folder with an index.yaml,
// formats one Go file in place, writes the license lines above a joined file, or does one step for a group of YAML
// files: the overlay, or the check of the joined file. It returns the exit status.
func Main(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("apigen", flag.ContinueOnError)
	flags.SetOutput(stderr)

	api := flags.String("api", "", "the api/ directory")
	folder := flags.String("folder", "", "the folder in it, such as guest/v1")
	schema := flags.String("schema", "", "the file for the published schema")
	openapi := flags.String("openapi", "", "the file for the OpenAPI document")
	bundle := flags.String("bundle", "", "the file for the bundle of a folder with an index.yaml")
	source := flags.String("format", "", "a Go file to format in place, in place of the other work")
	generated := flags.String("generated", "", "oapi-codegen's file, to finish in place")
	group := flags.String("group", "", "a group, such as workers/v1, for its overlay")
	joined := flags.String("joined", "", "the group's joined file, to check")
	out := flags.String("out", "", "the file for the overlay, checked file, or licensed file")
	unlicensed := flags.String("license", "", "a joined file to copy to out under license lines")

	err := flags.Parse(args)
	if err != nil {
		return usage
	}

	switch {
	case *source != "":
		err = gofmt(*source)
	case *unlicensed != "":
		err = license(*unlicensed, *out)
	case *bundle != "":
		err = join(*api, *folder, *bundle)
	case *generated != "":
		err = tidy(*generated)
	case *group != "":
		err = forGroup(*api, *group, *joined, *out)
	default:
		err = write(*api, *folder, *schema, *openapi)
	}

	if err != nil {
		_, _ = fmt.Fprintln(stderr, "apigen:", err)

		return 1
	}

	return 0
}

func write(api, folder, schema, openapi string) error {
	published, components, err := apigen.Documents(os.DirFS(api), folder)
	if err != nil {
		return fmt.Errorf("read %s: %w", folder, err)
	}

	err = save(schema, published)
	if err != nil {
		return err
	}

	return save(openapi, components)
}

func join(api, folder, bundle string) error {
	document, err := apigen.Bundle(os.DirFS(api), folder)
	if err != nil {
		return fmt.Errorf("bundle %s: %w", folder, err)
	}

	// The file is in Git, so it has one member to a line, which shows what a change does to it.
	indented := jsontext.Value(document)

	err = indented.Indent(jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("indent %s: %w", folder, err)
	}

	return saveJoined(bundle, append(indented, '\n'))
}

// license copies a joined file under its license lines.
func license(joined, out string) error {
	data, err := os.ReadFile(filepath.Clean(joined))
	if err != nil {
		return fmt.Errorf("read %s: %w", joined, err)
	}

	return saveJoined(out, data)
}

// saveJoined writes a joined file, which stays in the tree, under its license lines.
func saveJoined(file string, data []byte) error {
	return save(file, append([]byte(yamlLicense), data...))
}

// forGroup writes the overlay of a group. With joined, it copies that file to out once it passes, so nothing
// reads an unchecked one.
func forGroup(api, group, joined, out string) error {
	var data []byte

	var err error

	tree := os.DirFS(api)
	if joined == "" {
		data, err = apigen.Overlay(tree, group)
	} else {
		data, err = os.ReadFile(filepath.Clean(joined))
		if err == nil {
			err = apigen.Lint(tree, group, data)
		}
	}

	if err != nil {
		return fmt.Errorf("group %s: %w", group, err)
	}

	if joined != "" {
		return saveJoined(out, data)
	}

	return save(out, data)
}

// The first lines of a generated file that stays in the tree, which the check of licenses asks for.
const (
	goLicense   = "// SPDX-License-Identifier: Apache-2.0\n// Copyright Tony Burns\n\n"
	yamlLicense = "# SPDX-License-Identifier: Apache-2.0\n# Copyright Tony Burns\n\n"
)

// A generated file's package comment goes in its group's doc.go beside gen.go, because revive doesn't read a
// generated file and godoclint refuses a second comment.
var serverDoc = regexp.MustCompile(`(?m)^// Package .*\n//\n(// Code.*\n)`)

// tidy finishes a file of oapi-codegen, whose formatter needs the go command. Its template imports more than
// each file uses. Its server has a function Handler, which takes the name of the type that a group's handler.go
// declares, and HandlerFromMux does the same work. It also drops the server's package comment.
func tidy(file string) error {
	files := token.NewFileSet()

	parsed, err := parser.ParseFile(files, file, nil, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("parse %s: %w", file, err)
	}

	comments := ast.NewCommentMap(files, parsed, parsed.Comments)
	parsed.Decls = slices.DeleteFunc(parsed.Decls, func(declared ast.Decl) bool {
		function, ok := declared.(*ast.FuncDecl)

		return ok && function.Recv == nil && function.Name.Name == "Handler"
	})
	parsed.Comments = comments.Filter(parsed).Comments()

	for _, spec := range slices.Clone(parsed.Imports) {
		from, name := strings.Trim(spec.Path.Value, `"`), ""
		if spec.Name != nil {
			name = spec.Name.Name
		}

		if !astutil.UsesImport(parsed, from) {
			astutil.DeleteNamedImport(files, parsed, name, from)
		}
	}

	out := bytes.NewBufferString(goLicense)

	err = format.Node(out, files, parsed)
	if err != nil {
		return fmt.Errorf("print %s: %w", file, err)
	}

	err = save(file, serverDoc.ReplaceAll(out.Bytes(), []byte("$1\n")))
	if err != nil {
		return err
	}

	return gofmt(file)
}

// gofmt formats a file as the gofmt command does.
func gofmt(file string) error {
	data, err := os.ReadFile(filepath.Clean(file))
	if err == nil {
		data, err = format.Source(data)
	}

	if err != nil {
		return fmt.Errorf("format %s: %w", file, err)
	}

	return save(file, data)
}

func save(file string, data []byte) error {
	err := os.WriteFile(file, data, fileMode) //nolint:gosec // The build names the file.
	if err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}

	return nil
}
