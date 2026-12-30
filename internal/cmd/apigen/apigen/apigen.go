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

// Main writes the published schema and the OpenAPI document of one folder, bundles a folder with an index.yaml, or
// formats one Go file in place. It returns the exit status.
func Main(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("apigen", flag.ContinueOnError)
	flags.SetOutput(stderr)

	api := flags.String("api", "", "the api/ directory")
	folder := flags.String("folder", "", "the folder in it, such as guest/v1")
	schema := flags.String("schema", "", "the file for the published schema")
	openapi := flags.String("openapi", "", "the file for the OpenAPI document")
	bundle := flags.String("bundle", "", "the file for the bundle of a folder with an index.yaml")
	source := flags.String("format", "", "a Go file to format in place, in place of the other work")

	err := flags.Parse(args)
	if err != nil {
		return usage
	}

	switch {
	case *source != "":
		err = gofmt(*source)
	case *bundle != "":
		err = join(*api, *folder, *bundle)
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

	return save(bundle, document)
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
