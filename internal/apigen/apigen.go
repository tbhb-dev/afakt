// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package apigen lints the JSON Schema files under api/ and merges the definitions of one folder, so that code
// generators and publishing have a single document to read.
package apigen

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/santhosh-tekuri/jsonschema/v6"

	legacy "encoding/json" // The validator knows exact numbers only as this package's Number.
)

const (
	host    = "https://schemas.afakt.dev/"
	defs    = "#/$defs/"
	openAPI = "#/components/schemas/"
)

var errRefused = errors.New("schema refused")

// Definitions lints and merges the schema files of one folder, such as core/v1, and returns one JSON document that
// holds each definition under its name in $defs. The same files give the same bytes, and numbers stay as written.
// A file that breaks lint.json, a duplicate name, a reference with no target, a type that contains itself and a
// required name with no property are errors.
func Definitions(api fs.FS, folder string) ([]byte, error) {
	all, err := merge(api, folder)
	if err != nil {
		return nil, err
	}

	return encode(folder, map[string]any{"$defs": all})
}

// Documents checks and merges a folder as Definitions does. It returns the folder's published schema, then the same
// definitions as the components of an OpenAPI document, which is what oapi-codegen reads. There, an object with no
// fields also names its Go type, because oapi-codegen would make it a map that takes any field. A raw object names
// jsontext.Value, so that no decode changes it before its own schema has checked it.
func Documents(api fs.FS, folder string) ([]byte, []byte, error) {
	all, err := merge(api, folder)
	if err != nil {
		return nil, nil, err
	}

	published, err := encode(folder, map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     host + folder + "/schema.json",
		"$defs":   all,
	})
	if err != nil {
		return nil, nil, err
	}

	for _, name := range slices.Sorted(maps.Keys(all)) {
		err = walk(all[name], openAPI, func(string) error { return nil })
		if err != nil {
			return nil, nil, err
		}
	}

	components, err := encode(folder, map[string]any{
		"openapi":    "3.0.3",
		"info":       map[string]any{"title": folder, "version": path.Base(folder)},
		"paths":      map[string]any{},
		"components": map[string]any{"schemas": all},
	})

	return published, components, err
}

// merge returns the linted definitions of one folder under their names.
func merge(api fs.FS, folder string) (map[string]any, error) {
	compiler, rules, err := linter(api)
	if err != nil {
		return nil, err
	}

	files, err := fs.Glob(api, folder+"/*.json")
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("%w: no schemas in %s", errRefused, folder)
	}

	all, err := collect(api, compiler, rules, files)
	if err != nil {
		return nil, err
	}

	return all, join(all)
}

func encode(folder string, document map[string]any) ([]byte, error) {
	data, err := json.Marshal(document, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("merge %s: %w", folder, err)
	}

	return data, nil
}

// collect lints the files, merges their definitions and compiles each one.
func collect(
	api fs.FS,
	compiler *jsonschema.Compiler,
	rules *jsonschema.Schema,
	files []string,
) (map[string]any, error) {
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

			all[name] = found[name]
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

// join checks what lint.json can't state, and points each reference at the merged definitions. A type that contains
// itself has no depth limit, so join refuses it.
func join(all map[string]any) error {
	done := map[string]bool{} // False while the walk is inside the definition.

	var visit func(name string) error

	visit = func(name string) error {
		finished, seen := done[name]
		if seen && !finished {
			return fmt.Errorf("%w: %s contains itself", errRefused, name)
		}

		if seen {
			return nil
		}

		done[name] = false

		err := walk(all[name], defs, visit)
		done[name] = true

		return err
	}

	for _, name := range slices.Sorted(maps.Keys(all)) {
		err := visit(name)
		if err != nil {
			return err
		}
	}

	return nil
}

// walk visits one linted schema and the schemas inside it, and points each reference at prefix. It leaves default and
// examples alone, as they hold data.
func walk(node any, prefix string, visit func(name string) error) error {
	schema, _ := node.(map[string]any) // lint.json requires an object.

	if ref, ok := schema["$ref"].(string); ok {
		name := path.Base(ref)
		schema["$ref"] = prefix + name

		return visit(name)
	}

	properties, _ := schema["properties"].(map[string]any)
	if prefix == openAPI {
		goType(schema)
	}

	required, _ := schema["required"].([]any)

	for _, name := range required {
		key, _ := name.(string)
		if _, ok := properties[key]; !ok {
			return fmt.Errorf("%w: required name %q isn't in properties", errRefused, key)
		}
	}

	for _, key := range slices.Sorted(maps.Keys(properties)) {
		err := walk(properties[key], prefix, visit)
		if err != nil {
			return err
		}
	}

	if items, ok := schema["items"]; ok {
		return walk(items, prefix, visit)
	}

	return nil
}

// goType names the Go type of an object that oapi-codegen would get wrong. Another schema checks a raw object, so
// it has to reach that check as it was sent.
func goType(schema map[string]any) {
	properties, closed := schema["properties"].(map[string]any)
	if closed && len(properties) == 0 {
		schema["x-go-type"] = "struct{}"
	}

	if schema["additionalProperties"] == true {
		schema["x-go-type"] = "jsontext.Value"
		schema["x-go-type-import"] = map[string]any{"path": "encoding/json/jsontext"}
	}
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
		err = json.Unmarshal(data, &document, json.WithUnmarshalers(json.UnmarshalFromFunc(number)))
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

// number keeps a number as its text, because a float64 rounds large integers.
func number(decoder *jsontext.Decoder, value *any) error {
	if decoder.PeekKind() != jsontext.KindNumber {
		return errors.ErrUnsupported // Decode every other value as usual.
	}

	text, err := decoder.ReadValue()
	if err != nil {
		return fmt.Errorf("read a number: %w", err)
	}

	*value = legacy.Number(text)

	return nil
}
