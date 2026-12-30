// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package apigen is the apigen command, which the Bazel rules run.
package apigen

import (
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/apigen"
)

const (
	usage    = 2     // The exit status for arguments that don't parse.
	fileMode = 0o600 // The mode of a file that save makes.
)

// Main writes the published schema and the OpenAPI document of one folder, formats one Go file in place, or does
// one step for a group of YAML files: the overlay, or the check of the joined file. It returns the exit status.
func Main(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("apigen", flag.ContinueOnError)
	flags.SetOutput(stderr)

	api := flags.String("api", "", "the api/ directory")
	folder := flags.String("folder", "", "the folder in it, such as guest/v1")
	schema := flags.String("schema", "", "the file for the published schema")
	openapi := flags.String("openapi", "", "the file for the OpenAPI document")
	source := flags.String("format", "", "a Go file to format in place, in place of the other work")
	group := flags.String("group", "", "a group, such as workers/v1, for its overlay")
	joined := flags.String("joined", "", "the group's joined file, to check")
	out := flags.String("out", "", "the file for the overlay or checked file")

	err := flags.Parse(args)
	if err != nil {
		return usage
	}

	switch {
	case *source != "":
		err = gofmt(*source)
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

	return save(out, data)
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
