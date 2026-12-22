// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package apigen lints the JSON Schema files under api/ and merges the definitions of one folder, so that code
// generators and publishing have a single document to read.
package apigen

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	host = "https://schemas.afakt.dev/"
	defs = "#/$defs/"
)

var errRefused = errors.New("schema refused")

// Definitions lints and merges the schema files of one folder, such as core/v1, and returns each definition under its
// name. Every $ref in the result starts with prefix. A file that breaks lint.json, a duplicate name and a reference
// with no target are errors.
func Definitions(api fs.FS, folder, prefix string) (map[string]any, error) {
	compiler, rules, err := linter(api)
	if err != nil {
		return nil, err
	}

	files, err := fs.Glob(api, folder+"/*.json")
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("%w: no schemas in %s", errRefused, folder)
	}

	all, places := map[string]any{}, []string{}

	for _, file := range files {
		found, err := check(api, compiler, rules, file)
		if err != nil {
			return nil, err
		}

		for _, name := range slices.Sorted(maps.Keys(found)) {
			if all[name] != nil {
				return nil, fmt.Errorf("%w: two files define %s", errRefused, name)
			}

			all[name] = point(found[name], prefix)
			places = append(places, host+file+defs+name)
		}
	}

	for _, place := range places { // Compilation resolves references and parses patterns.
		_, err := compiler.Compile(place)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errRefused, err)
		}
	}

	return all, nil
}

// linter returns a compiler that reads nothing outside api/, and the compiled rules of lint.json.
func linter(api fs.FS) (*jsonschema.Compiler, *jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(jsonschema.SchemeURLLoader{}) // No scheme has a loader.

	err := load(api, compiler, "lint.json")
	if err != nil {
		return nil, nil, err
	}

	rules, err := compiler.Compile(host + "lint.json")
	if err != nil {
		return nil, nil, fmt.Errorf("compile lint.json: %w", err)
	}

	return compiler, rules, nil
}

// check lints one schema file and returns its definitions. It reads the file again, because the caller rewrites the
// references and the compiler's copy has to keep them.
func check(
	api fs.FS, compiler *jsonschema.Compiler, rules *jsonschema.Schema, file string,
) (map[string]any, error) {
	err := load(api, compiler, file)
	if err != nil {
		return nil, err
	}

	document, err := read(api, file)
	if err != nil {
		return nil, err
	}

	err = rules.Validate(document)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errRefused, file, err)
	}

	if document["$id"] != host+file {
		return nil, fmt.Errorf("%w: %s: $id must be %s", errRefused, file, host+file)
	}

	found, _ := document["$defs"].(map[string]any) // lint.json requires an object.

	return found, nil
}

func read(api fs.FS, file string) (map[string]any, error) {
	var document map[string]any

	data, err := fs.ReadFile(api, file)
	if err == nil {
		err = json.Unmarshal(data, &document)
	}

	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	return document, nil
}

// load gives one file to the compiler, under the address that its name makes.
func load(api fs.FS, compiler *jsonschema.Compiler, file string) error {
	document, err := read(api, file)
	if err != nil {
		return err
	}

	err = compiler.AddResource(host+file, document)
	if err != nil {
		return fmt.Errorf("add %s: %w", file, err)
	}

	return nil
}

// point retargets each $ref under node at the merged definitions.
func point(node any, prefix string) any {
	switch node := node.(type) {
	case map[string]any:
		for key, child := range node {
			if text, ok := child.(string); ok && key == "$ref" {
				node[key] = prefix + path.Base(text)
			} else {
				node[key] = point(child, prefix)
			}
		}
	case []any:
		for i, child := range node {
			node[i] = point(child, prefix)
		}
	}

	return node
}
