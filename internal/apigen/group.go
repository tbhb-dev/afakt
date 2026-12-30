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
// generator writes a second type. It refuses a $ref to a missing file, two files that give one component its name,
// which the bundler only warns about, and a file of the group that nothing leads to, which the bundler drops
// without a word.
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

	files, err := fs.Glob(api, group+"/*/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("list the files of %s: %w", group, err)
	}

	for _, file := range files {
		if !seen[file] {
			return nil, fmt.Errorf(
				"%w: api/%s isn't in the joined file: list it in api/%s/index.yaml, refer to it "+
					"from a listed file, or delete it",
				errRefused,
				file,
				group,
			)
		}
	}

	return overlay(group, queue[1:])
}

// overlay writes the overlay for the files that the index leads to.
func overlay(group string, files []string) ([]byte, error) {
	// An overlay needs an action, and a group may take no type from elsewhere. So the first one changes nothing.
	actions := []any{map[string]any{"target": "$.info", "update": map[string]any{}}}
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

		if kind == schemasKey && !strings.HasPrefix(file, group+"/") {
			owner, _, _ := strings.Cut(file, "/")
			actions = append(actions, map[string]any{
				"target": "$.components.schemas." + name,
				"update": map[string]any{
					"x-go-type": owner + "." + name,
					"x-go-type-import": map[string]any{
						"name": owner,
						"path": "go.tbhb.dev/afakt/sdk/go/" + owner,
					},
				},
			})
		}
	}

	return encode(group, map[string]any{
		"overlay": "1.0.0",
		"info":    map[string]any{title: "Go types of other folders", "version": "v1"},
		"actions": actions,
	})
}

// targets returns the files that a file's $ref members lead to.
func targets(api fs.FS, file string) ([]string, error) {
	var document any

	data, err := fs.ReadFile(api, file)
	if err == nil {
		err = yaml.Unmarshal(data, &document)
	}

	if err != nil {
		return nil, fmt.Errorf("read api/%s: %w", file, err)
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
		schemaKey: draft, idKey: host + group + "/joined.json", title: group, defsKey: all,
	})
	if err != nil {
		return fmt.Errorf("%w: %s breaks api/lint.json: %w", errRefused, group, err)
	}

	return nil
}
