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

// Overlay follows each $ref from the index.yaml of a group, such as workers/v1, and returns the OpenAPI overlay
// that gives each schema of another folder its Go type from that folder's package in sdk/go. Without it, the
// generator writes a second type. It also gives each raw object of the group the Go type that keeps its bytes. It
// refuses a $ref to a missing file, two files that give one component its name, which the bundler only warns about,
// and a file of the group that nothing leads to, which the bundler drops without a word. Only the schemas of the
// data of each secret type stay outside: they're JSON Schema.
func Overlay(api fs.FS, group string) ([]byte, error) {
	queue := []string{group + "/index.yaml"}
	seen := map[string]bool{queue[0]: true}

	for next := 0; next < len(queue); next++ {
		targets, err := targets(api, queue[next])
		if err != nil {
			return nil, err
		}

		for _, target := range targets {
			if !seen[target] {
				seen[target] = true
				queue = append(queue, target)
			}
		}
	}

	err := unlisted(api, group, seen)
	if err != nil {
		return nil, err
	}

	return overlay(api, group, queue[1:])
}

// dataSchemas is the one folder whose files nothing in a joined file leads to.
const dataSchemas = "secrets/v1/data"

// unlisted refuses a YAML or JSON file of the group, at any depth, that isn't in seen.
func unlisted(api fs.FS, group string, seen map[string]bool) error {
	// The joined file that the generate target writes, and what a build without a sandbox leaves beside it.
	written := []string{group + "/openapi.yaml", group + "/bundle.yaml", group + "/overlay.yaml"}

	err := fs.WalkDir(api, group, func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && file == dataSchemas:
			return fs.SkipDir
		case entry.IsDir() || seen[file] || slices.Contains(written, file) ||
			!slices.Contains([]string{".yaml", ".yml", ".json"}, path.Ext(file)):
			return nil
		}

		return fmt.Errorf(
			"%w: api/%s isn't in the joined file: list it in api/%s/index.yaml, refer to it "+
				"from a listed file, or delete it",
			errRefused,
			file,
			group,
		)
	})
	if err != nil {
		return fmt.Errorf("check the files of %s: %w", group, err)
	}

	return nil
}

// overlay writes the overlay for the files that the index leads to.
func overlay(api fs.FS, group string, files []string) ([]byte, error) {
	// An overlay needs an action, and a group may take no type from elsewhere. So the first one changes nothing.
	actions := []any{action("$.info", map[string]any{})}
	names := map[string]string{}

	for _, file := range files {
		kind, name := path.Base(path.Dir(file)), strings.TrimSuffix(path.Base(file), ".yaml")
		if kind == "paths" {
			continue
		}

		if first, taken := names[kind+"/"+name]; taken {
			return nil, fmt.Errorf(
				"%w: api/%s and api/%s are both %s in the joined file, because a file's name "+
					"is its component's name: rename one of them",
				errRefused,
				first,
				file,
				name,
			)
		}

		names[kind+"/"+name] = file

		if kind != "schemas" {
			continue
		}

		if strings.HasPrefix(file, group+"/") {
			schema, err := yamlFile(api, file)
			if err != nil {
				return nil, err
			}

			actions = append(actions, rawObjects(schema, "$.components.schemas."+name)...)

			continue
		}

		owner, _, _ := strings.Cut(file, "/")
		actions = append(actions, action("$.components.schemas."+name, map[string]any{
			"x-go-type": owner + "." + name,
			"x-go-type-import": map[string]any{
				"name": owner,
				"path": "go.tbhb.dev/afakt/sdk/go/" + owner,
			},
		}))
	}

	return encode(group, map[string]any{
		"overlay": "1.0.0",
		"info":    map[string]any{title: "Go types of other folders", "version": "v1"},
		"actions": actions,
	})
}

// action is an action of an overlay, which adds update to what target finds.
func action(target string, update map[string]any) map[string]any {
	return map[string]any{"target": target, "update": update}
}

// rawObjects returns an action for each raw object of a schema file, at its place in the joined file.
func rawObjects(node any, target string) []any {
	schema, _ := node.(map[string]any)

	var actions []any

	if schema["additionalProperties"] == true {
		var update map[string]any
		if schema["writeOnly"] == true {
			update = map[string]any{
				"x-go-type": "common.HiddenJSON",
				"x-go-type-import": map[string]any{
					"name": "common",
					"path": "go.tbhb.dev/afakt/sdk/go/common",
				},
			}
		} else {
			update = map[string]any{"additionalProperties": true}
			goType(update)
			delete(update, "additionalProperties")
		}

		actions = append(actions, action(target, update))
	}

	properties, _ := schema["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		actions = append(actions, rawObjects(properties[name], target+".properties."+name)...)
	}

	if items, ok := schema["items"]; ok {
		actions = append(actions, rawObjects(items, target+".items")...)
	}

	return actions
}

func yamlFile(api fs.FS, file string) (any, error) {
	var document any

	data, err := fs.ReadFile(api, file)
	if err == nil {
		err = yaml.Unmarshal(data, &document)
	}

	if err != nil {
		return nil, fmt.Errorf("read api/%s: %w", file, err)
	}

	return document, nil
}

// targets returns the files that a file's $ref members lead to.
func targets(api fs.FS, file string) ([]string, error) {
	document, err := yamlFile(api, file)
	if err != nil {
		return nil, err
	}

	var found []string

	for _, ref := range refs(document) {
		target, _, _ := strings.Cut(ref, "#")
		if target == "" {
			continue
		}

		target = path.Join(path.Dir(file), target)

		_, err = fs.Stat(api, target)
		if err != nil {
			return nil, fmt.Errorf(
				"%w: api/%s refers to %s, and there's no such file: fix that $ref, or add the "+
					"file",
				errRefused,
				file,
				ref,
			)
		}

		found = append(found, target)
	}

	return found, nil
}

// refs returns the value of every $ref that a node holds.
func refs(node any) []string {
	var found []string

	switch node := node.(type) {
	case []any:
		for _, child := range node {
			found = append(found, refs(child)...)
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(node)) {
			if ref, ok := node[key].(string); ok && key == "$ref" {
				found = append(found, ref)
			}

			found = append(found, refs(node[key])...)
		}
	}

	return found
}

// Lint checks the component schemas of a group's joined file as merge checks a folder of JSON Schema: by the rules
// of lint.json, with camelCase fields, and without a type that contains itself.
func Lint(api fs.FS, group string, joined []byte) error {
	var document struct {
		Components struct {
			Schemas map[string]any `yaml:"schemas"`
		} `yaml:"components"`
	}

	err := yaml.Unmarshal(joined, &document)
	if err != nil {
		return fmt.Errorf("read the joined file of %s: %w", group, err)
	}

	rules, err := linter(api)
	if err != nil {
		return err
	}

	all := document.Components.Schemas

	// It also points each $ref where lint.json expects it.
	err = join(all)

	for _, name := range slices.Sorted(maps.Keys(all)) {
		if err == nil {
			err = spelled(all[name], camelCase)
		}
	}

	if err != nil {
		return err
	}

	err = rules.Validate(map[string]any{
		"$schema": draft, "$id": host + group + "/joined.json", title: group, "$defs": all,
	})
	if err != nil {
		return fmt.Errorf("%w: %s breaks api/lint.json: %w", errRefused, group, err)
	}

	return nil
}
