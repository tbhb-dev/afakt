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
// a type are errors, which name the file and the operation. A 204 is the empty answer: it has a description and no
// content member, not even an empty one.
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
				return nil, fmt.Errorf("%w: %s: %s: another file has this path",
					errRefused, file, route)
			}

			all[route] = document[route]

			err = operations(file, route, document[route], types, ids)
			if err != nil {
				return nil, err
			}
		}
	}

	return all, nil
}

// operations checks each operation of one path, and adds its operationId to ids, which says where each one is.
func operations(file, route string, item any, types map[string]any, ids map[string]string) error {
	methods, _ := item.(map[string]any)
	if len(methods) == 0 {
		return fmt.Errorf("%w: %s: %s: no operation", errRefused, file, route)
	}

	for _, method := range slices.Sorted(maps.Keys(methods)) {
		name := file + ": " + strings.ToUpper(method) + " " + route
		fields, _ := methods[method].(map[string]any)

		wrong := fault(method, fields, types)
		if wrong != "" {
			return fmt.Errorf("%w: %s: %s", errRefused, name, wrong)
		}

		operationID, _ := fields["operationId"].(string)
		if first, taken := ids[operationID]; taken {
			return fmt.Errorf("%w: %s: operationId %s is also in %s",
				errRefused, name, operationID, first)
		}

		ids[operationID] = name
	}

	return nil
}

// fault says what's wrong with an operation by itself, or nothing.
func fault(method string, fields, types map[string]any) string {
	switch operationID, _ := fields["operationId"].(string); {
	case !slices.Contains([]string{"delete", "get", "patch", "post", "put"}, method):
		return "a path holds only delete, get, patch, post and put"
	case operationID == "":
		return "no operationId"
	}

	wrong := audited(fields[audit])
	if wrong == "" {
		wrong = answered(fields["responses"])
	}

	if wrong == "" {
		wrong = referred(fields, types)
	}

	return wrong
}

// audited checks that a section names the records of a call, and says of them what a reader has to know. Without
// records, it says why.
func audited(section any) string {
	fields, _ := section.(map[string]any)

	records, ok := fields["records"].([]any)
	if !ok {
		return "no " + audit + " with a list of records"
	}

	needed := []string{"when", "holds", "never_holds", "on_failure"}
	if len(records) == 0 {
		needed = []string{"why"}
	}

	for _, key := range needed {
		if text, _ := fields[key].(string); text == "" {
			return audit + " has no " + key
		}
	}

	return ""
}

// answered checks that each answer has a description, and either is a 204 without a body or has a body, and each
// body a named type.
func answered(responses any) string {
	answers, _ := responses.(map[string]any)
	if len(answers) == 0 {
		return "no answer"
	}

	for _, status := range slices.Sorted(maps.Keys(answers)) {
		answer, _ := answers[status].(map[string]any)
		if text, _ := answer["description"].(string); text == "" {
			return "answer " + status + " has no description"
		}

		member, there := answer["content"]
		if status == "204" {
			if there {
				return "answer 204 has a body"
			}

			continue
		}

		wrong := typed(status, member)
		if wrong != "" {
			return wrong
		}
	}

	return ""
}

// typed checks that an answer has a body, and each of its media types a named type.
func typed(status string, member any) string {
	content, _ := member.(map[string]any)
	if len(content) == 0 {
		return "answer " + status + " has no type"
	}

	for _, media := range slices.Sorted(maps.Keys(content)) {
		body, _ := content[media].(map[string]any)
		schema, _ := body["schema"].(map[string]any)

		if schema["$ref"] == nil {
			return "answer " + status + " has no type for " + media
		}
	}

	return ""
}

// referred checks that every reference inside a node names one of the types.
func referred(node any, types map[string]any) string {
	var children []any

	switch node := node.(type) {
	case []any:
		children = node
	case map[string]any:
		if ref, has := node["$ref"]; has {
			target, _ := ref.(string)

			name, component := strings.CutPrefix(target, openAPI)
			if !component || types[name] == nil {
				return fmt.Sprintf("%q names no type", target)
			}
		}

		for _, key := range slices.Sorted(maps.Keys(node)) {
			children = append(children, node[key])
		}
	}

	for _, child := range children {
		wrong := referred(child, types)
		if wrong != "" {
			return wrong
		}
	}

	return ""
}
