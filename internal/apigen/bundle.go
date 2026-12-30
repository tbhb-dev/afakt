// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Bundle joins the index.yaml of one folder, such as guest/v1, with the path files that it names and the folder's
// schemas/*.yaml, one component to a file, into one OpenAPI document. A schema keeps the rules of lint.json, and a
// reference may only name a file in schemas/. A path file that the index leaves out, an operation without an
// operationId of its own and an answer without a description are errors. The document is JSON, which is YAML too.
func Bundle(api fs.FS, folder string) ([]byte, error) {
	schemas, err := components(api, folder)
	if err != nil {
		return nil, err
	}

	document, err := readYAML(api, folder+"/index.yaml")
	if err != nil {
		return nil, err
	}

	routes, err := indexed(api, folder, document, schemas)
	if err != nil {
		return nil, err
	}

	document["paths"], document["components"] = routes, map[string]any{"schemas": schemas}

	return encode(folder, document)
}

// components returns the linted schemas of a folder under the names of their files.
func components(api fs.FS, folder string) (map[string]any, error) {
	files, err := fs.Glob(api, folder+"/schemas/*.yaml")
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("%w: no schemas in %s/schemas", errRefused, folder)
	}

	all := map[string]any{}

	for _, file := range files {
		schema, err := readYAML(api, file)
		if err == nil {
			err = point(schema, file, folder, defs)
		}

		if err != nil {
			return nil, err
		}

		all[strings.TrimSuffix(path.Base(file), ".yaml")] = schema
	}

	err = linted(api, folder, all)
	if err != nil {
		return nil, err
	}

	for _, name := range slices.Sorted(maps.Keys(all)) {
		err = walk(all[name], openAPI, func(string) error { return nil })
		if err != nil {
			return nil, err
		}
	}

	if wrong := referred(all, all); wrong != "" {
		return nil, fmt.Errorf("%w: %s: %s", errRefused, folder, wrong)
	}

	return all, nil
}

// linted checks the schemas of a folder by lint.json and for how their fields are spelled, and points their references
// at each other.
func linted(api fs.FS, folder string, all map[string]any) error {
	rules, err := linter(api)
	if err != nil {
		return err
	}

	err = rules.Validate(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     host + folder + "/bundle.json",
		"title":   folder,
		"$defs":   all,
	})
	if err != nil {
		return fmt.Errorf("%w: %s: %w", errRefused, folder, err)
	}

	spelling := camelCase
	if strings.HasPrefix(folder, "guest/") {
		spelling = snakeCase
	}

	for _, name := range slices.Sorted(maps.Keys(all)) {
		err = spelled(all[name], spelling)
		if err != nil {
			return err
		}
	}

	return join(all)
}

// indexed returns the paths of the index, each read from its file.
func indexed(api fs.FS, folder string, index, schemas map[string]any) (map[string]any, error) {
	entries, _ := index["paths"].(map[string]any)
	routes, ids, used := map[string]any{}, map[string]bool{}, []string{}

	for _, route := range slices.Sorted(maps.Keys(entries)) {
		entry, _ := entries[route].(map[string]any)
		ref, _ := entry["$ref"].(string)
		file := path.Join(folder, ref)

		item, err := readYAML(api, file)
		if err == nil {
			err = point(item, file, folder, openAPI)
		}

		if err != nil {
			return nil, fmt.Errorf("%s: %w", route, err)
		}

		wrong := described(item, schemas, ids)
		if wrong != "" {
			return nil, fmt.Errorf("%w: %s: %s", errRefused, file, wrong)
		}

		routes[route], used = item, append(used, file)
	}

	files, err := fs.Glob(api, folder+"/paths/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("list the paths of %s: %w", folder, err)
	}

	for _, file := range files {
		if !slices.Contains(used, file) {
			return nil, fmt.Errorf("%w: %s: index.yaml leaves it out", errRefused, file)
		}
	}

	return routes, nil
}

// described says what's wrong with the operations of one path, or nothing. It adds their operationIds to ids.
func described(item, schemas map[string]any, ids map[string]bool) string {
	for _, method := range slices.Sorted(maps.Keys(item)) {
		fields, _ := item[method].(map[string]any)

		operationID, _ := fields["operationId"].(string)
		if operationID == "" || ids[operationID] {
			return method + " has no operationId of its own"
		}

		ids[operationID] = true

		answers, _ := fields["responses"].(map[string]any)
		for _, status := range slices.Sorted(maps.Keys(answers)) {
			answer, _ := answers[status].(map[string]any)
			if text, _ := answer["description"].(string); text == "" {
				return method + " has an answer without a description"
			}
		}

		if wrong := referred(fields, schemas); wrong != "" {
			return wrong
		}
	}

	return ""
}

// point rewrites each reference of a node to prefix and the name of its file, which must be in the folder's schemas/.
func point(node any, file, folder, prefix string) error {
	var children []any

	switch node := node.(type) {
	case []any:
		children = node
	case map[string]any:
		if ref, has := node["$ref"].(string); has {
			target := path.Join(path.Dir(file), ref)
			if path.Dir(target) != folder+"/schemas" || path.Ext(target) != ".yaml" {
				return fmt.Errorf("%w: %s: %q isn't a file in schemas/", errRefused, file, ref)
			}

			node["$ref"] = prefix + strings.TrimSuffix(path.Base(target), ".yaml")

			return nil
		}

		for _, key := range slices.Sorted(maps.Keys(node)) {
			children = append(children, node[key])
		}
	}

	for _, child := range children {
		err := point(child, file, folder, prefix)
		if err != nil {
			return err
		}
	}

	return nil
}

func readYAML(api fs.FS, file string) (map[string]any, error) {
	var document map[string]any

	data, err := fs.ReadFile(api, file)
	if err == nil {
		err = yaml.Unmarshal(data, &document)
	}

	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	if document == nil {
		return nil, fmt.Errorf("%w: %s is empty", errRefused, file)
	}

	return document, nil
}
