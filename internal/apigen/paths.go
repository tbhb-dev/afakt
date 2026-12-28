// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen

import (
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

const audit = "x-afakt-audit"

// paths returns the paths of the folder's paths/*.json files. Each file is OpenAPI's Paths Object, and refers to the
// folder's types as components. A folder without such files has no paths. A reference with no target, an operation
// without an operationId or a whole audit section, a path or an operationId that's there twice, and an answer without
// a type are errors, which name the file and the operation.
func paths(api fs.FS, folder string, types map[string]any) (map[string]any, error) {
	files, err := fs.Glob(api, folder+"/paths/*.json")
	if err != nil {
		return nil, fmt.Errorf("list the paths of %s: %w", folder, err)
	}

	all, ids := map[string]any{}, map[string]string{}

	for _, file := range files {
		document, err := read(api, file)
		if err != nil {
			return nil, err
		}

		for _, route := range slices.Sorted(maps.Keys(document)) {
			if all[route] != nil {
				return nil, fmt.Errorf("%w: %s: %s: another file has this path", errRefused, file, route)
			}

			all[route] = document[route]
			methods, _ := document[route].(map[string]any)

			if len(methods) == 0 {
				return nil, fmt.Errorf("%w: %s: %s: no operation", errRefused, file, route)
			}

			for _, method := range slices.Sorted(maps.Keys(methods)) {
				name := file + ": " + strings.ToUpper(method) + " " + route

				id, err := operation(method, methods[method], types)
				if err != nil {
					return nil, fmt.Errorf("%w: %s: %w", errRefused, name, err)
				}

				if first, taken := ids[id]; taken {
					return nil, fmt.Errorf("%w: %s: operationId %s is also in %s", errRefused, name, id, first)
				}

				ids[id] = name
			}
		}
	}

	return all, nil
}

// operation checks one operation of a path, and returns its operationId.
func operation(method string, node any, types map[string]any) (string, error) {
	if !slices.Contains([]string{"delete", "get", "patch", "post", "put"}, method) {
		return "", fmt.Errorf("a path holds only delete, get, patch, post and put")
	}

	fields, _ := node.(map[string]any)

	id, _ := fields["operationId"].(string)
	if id == "" {
		return "", fmt.Errorf("no operationId")
	}

	err := audited(fields[audit])
	if err == nil {
		err = answered(fields["responses"])
	}

	if err == nil {
		err = referred(fields, types)
	}

	return id, err
}

// audited checks that a section names the records of a call, and says of them what a reader has to know. Without
// records, it says why.
func audited(section any) error {
	fields, _ := section.(map[string]any)

	records, ok := fields["records"].([]any)
	if !ok {
		return fmt.Errorf("no %s with a list of records", audit)
	}

	needed := []string{"when", "holds", "never_holds", "on_failure"}
	if len(records) == 0 {
		needed = []string{"why"}
	}

	for _, key := range needed {
		if text, _ := fields[key].(string); text == "" {
			return fmt.Errorf("%s has no %s", audit, key)
		}
	}

	return nil
}

// answered checks that each answer has a body, and each body a named type.
func answered(responses any) error {
	answers, _ := responses.(map[string]any)
	if len(answers) == 0 {
		return fmt.Errorf("no answer")
	}

	for _, status := range slices.Sorted(maps.Keys(answers)) {
		answer, _ := answers[status].(map[string]any)

		content, _ := answer["content"].(map[string]any)
		if len(content) == 0 {
			return fmt.Errorf("answer %s has no type", status)
		}

		for _, media := range slices.Sorted(maps.Keys(content)) {
			body, _ := content[media].(map[string]any)
			schema, _ := body["schema"].(map[string]any)

			if schema["$ref"] == nil {
				return fmt.Errorf("answer %s has no type for %s", status, media)
			}
		}
	}

	return nil
}

// referred checks that every reference inside a node names one of the types.
func referred(node any, types map[string]any) error {
	var children []any

	switch node := node.(type) {
	case []any:
		children = node
	case map[string]any:
		if ref, has := node["$ref"]; has {
			target, _ := ref.(string)

			name, component := strings.CutPrefix(target, openAPI)
			if !component || types[name] == nil {
				return fmt.Errorf("%q names no type", ref)
			}
		}

		for _, key := range slices.Sorted(maps.Keys(node)) {
			children = append(children, node[key])
		}
	}

	for _, child := range children {
		err := referred(child, types)
		if err != nil {
			return err
		}
	}

	return nil
}
