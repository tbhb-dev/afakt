// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package apigen lints the JSON Schema files under api/ and merges the definitions of one folder and its operations,
// so that code generators and publishing have a single document to read.
package apigen

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	legacy "encoding/json" // The validator knows exact numbers only as this package's Number.
)

const (
	host    = "https://schemas.afakt.dev/"
	defs    = "#/$defs/"
	openAPI = "#/components/schemas/"
)

var errRefused = errors.New("schema refused")

// afakt's APIs name their fields in camelCase, with ID and never Id. Only the guest's has snake_case.
// lint.json takes both.
var (
	camelCase = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)
	mixedID   = regexp.MustCompile(`Ids?([A-Z0-9]|$)`)
	snakeCase = regexp.MustCompile(`^_?[a-z][a-z0-9_]*$`)
	// The form of an enum value of the server's API and of events.
	capitalCase = regexp.MustCompile(`^[A-Z][^-_]*$`)
)

// asIs is what the description of an enum says before the reason why it keeps another spelling.
const asIs = "Not CamelCase: "

// Documents lints and merges the schema files of one folder, such as core/v1. It returns the folder's published
// schema, which holds each definition under its name in $defs, then the same definitions as the components of an
// OpenAPI document, which oapi-codegen and the client generators read, with the paths of paths/*.json. There, an
// object with no fields also names its Go type, because oapi-codegen would make it a map that takes any field. A raw
// object names jsontext.Value, so that no decode changes it before its own schema has checked it. The same files give
// the same bytes, and numbers stay as written. A file that breaks lint.json, a duplicate name, a reference with no
// target, a type that contains itself, a required name with no property and a field's name in the other folders' case
// are errors, and so is what paths refuses. In server and events folders, an enum value that doesn't start with a
// capital letter, or has - or _, is an error too, unless the schema's description has "Not CamelCase: " and why.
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

	routes, err := paths(api, folder, all)
	if err != nil {
		return nil, nil, err
	}

	if strings.HasPrefix(folder, "server/") || strings.HasPrefix(folder, "events/") {
		err = errors.Join(cased(all), cased(routes))
		if err != nil {
			return nil, nil, err
		}
	}

	components, err := encode(folder, map[string]any{
		"openapi":    "3.0.3",
		"info":       map[string]any{"title": folder, "version": path.Base(folder)},
		"paths":      routes,
		"components": map[string]any{"schemas": all},
	})

	return published, components, err
}

// merge returns the linted definitions of one folder under their names.
func merge(api fs.FS, folder string) (map[string]any, error) {
	rules, err := linter(api)
	if err != nil {
		return nil, err
	}

	files, err := fs.Glob(api, folder+"/*.json")
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("%w: no schemas in %s", errRefused, folder)
	}

	all, err := collect(api, rules, files)
	if err != nil {
		return nil, err
	}

	spelling := camelCase
	if strings.HasPrefix(folder, "guest/") {
		spelling = snakeCase
	}

	for _, name := range slices.Sorted(maps.Keys(all)) {
		err = spelled(all[name], spelling)
		if err != nil {
			return nil, err
		}
	}

	return all, join(all)
}

// spelled checks the name of each field of one linted schema and of the schemas inside it.
func spelled(node any, spelling *regexp.Regexp) error {
	schema, _ := node.(map[string]any) // lint.json requires an object.
	properties, _ := schema["properties"].(map[string]any)

	for _, name := range slices.Sorted(maps.Keys(properties)) {
		if !spelling.MatchString(name) {
			return fmt.Errorf("%w: the field %q doesn't match %s", errRefused, name, spelling)
		}

		if spelling == camelCase && mixedID.MatchString(name) {
			return fmt.Errorf("%w: the field %q writes ID as Id", errRefused, name)
		}

		err := spelled(properties[name], spelling)
		if err != nil {
			return err
		}
	}

	if items, ok := schema["items"]; ok {
		return spelled(items, spelling)
	}

	return nil
}

// cased checks the enum values of every schema in node. It leaves default and examples alone, as they hold data.
func cased(node any) error {
	switch node := node.(type) {
	case []any:
		for _, child := range node {
			err := cased(child)
			if err != nil {
				return err
			}
		}
	case map[string]any:
		return errors.Join(casedEnum(node), casedMembers(node))
	}

	return nil
}

// casedMembers checks what's inside one object.
func casedMembers(node map[string]any) error {
	for _, key := range slices.Sorted(maps.Keys(node)) {
		child := node[key]

		// The members of properties are names of fields, so none of them holds data.
		if fields, ok := child.(map[string]any); ok && key == "properties" {
			child = slices.Collect(maps.Values(fields))
		} else if key == "default" || key == "examples" || key == "example" {
			continue
		}

		err := cased(child)
		if err != nil {
			return err
		}
	}

	return nil
}

// casedEnum checks the enum of one schema, if it has one without a reason.
func casedEnum(schema map[string]any) error {
	text, _ := schema["description"].(string)
	if _, reason, _ := strings.Cut(text, asIs); strings.TrimSpace(reason) != "" {
		return nil
	}

	values, _ := schema["enum"].([]any)
	for _, value := range values {
		if text, ok := value.(string); ok && !capitalCase.MatchString(text) {
			return fmt.Errorf(
				"%w: the enum value %q doesn't match %s, and its description has no %q",
				errRefused,
				text,
				capitalCase,
				asIs,
			)
		}
	}

	return nil
}

func encode(folder string, document map[string]any) ([]byte, error) {
	data, err := json.Marshal(document, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("merge %s: %w", folder, err)
	}

	return data, nil
}

// collect lints the files, merges their definitions and resolves each file.
func collect(api fs.FS, rules *jsonschema.Resolved, files []string) (map[string]any, error) {
	all, sources := map[string]any{}, map[string]*jsonschema.Schema{}

	for _, file := range files {
		document, err := check(api, rules, file)
		if err != nil {
			return nil, err
		}

		// The validator's decoder refuses some numbers that lint.json allows, such as a length of 1e1 and a default of
		// 1e400. References and patterns hold no numbers, so this copy has a zero for each.
		sources[host+file], err = parse(file, document, json.WithMarshalers(json.MarshalFunc(zero)))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errRefused, err)
		}

		found, _ := document["$defs"].(map[string]any) // lint.json requires an object.

		for _, name := range slices.Sorted(maps.Keys(found)) {
			if all[name] != nil {
				return nil, fmt.Errorf("%w: two files define %s", errRefused, name)
			}

			all[name] = found[name]
		}
	}

	return all, resolve(sources)
}

// resolve finds the target of each reference and compiles each pattern. The sources are under their addresses, and a
// reference can reach only them.
func resolve(sources map[string]*jsonschema.Schema) error {
	var (
		options  jsonschema.ResolveOptions
		siblings []string // What the current source loaded, because an error in a sibling doesn't name it.
	)

	options.Loader = func(address *url.URL) (*jsonschema.Schema, error) {
		source, ok := sources[address.String()]
		if !ok {
			return nil, fmt.Errorf("no schema file is %s: %w", address, fs.ErrNotExist)
		}

		siblings = append(siblings, address.String())

		return source.CloneSchemas(), nil
	}

	for _, address := range slices.Sorted(maps.Keys(sources)) {
		siblings = nil

		_, err := sources[address].Resolve(&options)
		if err != nil {
			slices.Sort(siblings)

			return fmt.Errorf(
				"%w: resolve %s, siblings loaded %q: %w",
				errRefused,
				address,
				siblings,
				err,
			)
		}
	}

	return nil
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

	err := texts(schema)
	if err != nil {
		return err
	}

	properties, _ := schema["properties"].(map[string]any)
	if prefix == openAPI {
		// lint.json allows no other list of types than an integer or null.
		if _, nullable := schema["type"].([]any); nullable {
			schema["type"], schema["nullable"] = "integer", true
		}

		// OpenAPI 3.0 has no propertyNames. The published schema keeps the key pattern.
		delete(schema, "propertyNames")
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
		err = walk(properties[key], prefix, visit)
		if err != nil {
			return err
		}
	}

	if items, ok := schema["items"]; ok {
		return walk(items, prefix, visit)
	}

	return nil
}

// texts checks that the enum of a string holds only strings. lint.json asks for that too, but the validator takes a
// number that is out of its range, such as 1e9999999, for a string.
func texts(schema map[string]any) error {
	if schema["type"] != "string" {
		return nil
	}

	values, _ := schema["enum"].([]any)
	for _, value := range values {
		if _, ok := value.(string); !ok {
			return fmt.Errorf("%w: enum value %v isn't a string", errRefused, value)
		}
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

// linter returns the rules of lint.json, which can refer only to themselves.
func linter(api fs.FS) (*jsonschema.Resolved, error) {
	document, err := read(api, "lint.json")
	if err != nil {
		return nil, err
	}

	schema, err := parse("lint.json", document)
	if err != nil {
		return nil, err
	}

	rules, err := schema.Resolve(nil)
	if err != nil {
		return nil, fmt.Errorf("resolve lint.json: %w", err)
	}

	return rules, nil
}

// check lints one schema file and returns it.
func check(api fs.FS, rules *jsonschema.Resolved, file string) (map[string]any, error) {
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

	return document, nil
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

// parse gives a document to the validator's own decoder.
func parse(
	file string,
	document map[string]any,
	options ...json.Options,
) (*jsonschema.Schema, error) {
	var schema jsonschema.Schema

	data, err := json.Marshal(document, options...)
	if err == nil {
		err = schema.UnmarshalJSON(data)
	}

	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	return &schema, nil
}

func zero(legacy.Number) ([]byte, error) { return []byte("0"), nil }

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
