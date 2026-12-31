// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type listSchema struct {
	Ref        string                `yaml:"$ref"`
	Type       any                   `yaml:"type"`
	Nullable   bool                  `yaml:"nullable"`
	Required   []string              `yaml:"required"`
	Properties map[string]listSchema `yaml:"properties"`
	MinItems   int                   `yaml:"minItems"`
}

type listResponse struct {
	Ref     string `yaml:"$ref"`
	Content map[string]struct {
		Schema listSchema `yaml:"schema"`
	} `yaml:"content"`
}

func resolveListSchema(schema listSchema, components map[string]listSchema) listSchema {
	// A chain longer than the component map has a cycle.
	for range len(components) + 1 {
		if schema.Ref == "" {
			return schema
		}

		name, local := strings.CutPrefix(schema.Ref, "#/components/schemas/")
		if !local {
			break
		}

		schema = components[name]
	}

	var missing listSchema

	return missing
}

func isListEnvelope(schema listSchema, components map[string]listSchema) bool {
	schema = resolveListSchema(schema, components)
	if schema.Type != "object" || schema.Nullable {
		return false
	}

	for name, property := range schema.Properties {
		property = resolveListSchema(property, components)
		if slices.Contains(schema.Required, name) &&
			property.Type == "array" && !property.Nullable && property.MinItems == 0 {
			return true
		}
	}

	return false
}

// TestListResponses checks api-001 against //api:openapi.
func TestListResponses(t *testing.T) {
	t.Parallel()

	var spec struct {
		Paths map[string]struct {
			Get struct {
				ID        string                  `yaml:"operationId"`
				Responses map[string]listResponse `yaml:"responses"`
			} `yaml:"get"`
		} `yaml:"paths"`
		Components struct {
			Schemas   map[string]listSchema   `yaml:"schemas"`
			Responses map[string]listResponse `yaml:"responses"`
		} `yaml:"components"`
	}

	data, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}

	err = yaml.Unmarshal(data, &spec)
	if err != nil {
		t.Fatal(err)
	}

	found := false

	for path, item := range spec.Paths {
		if !strings.HasPrefix(item.Get.ID, "list") {
			continue
		}

		found = true

		response := item.Get.Responses["200"]

		name, local := strings.CutPrefix(response.Ref, "#/components/responses/")
		if local {
			response = spec.Components.Responses[name]
		}

		if !isListEnvelope(response.Content["application/json"].Schema, spec.Components.Schemas) {
			t.Errorf("GET %s (%s) needs a 200 JSON object with a required array that permits []",
				path, item.Get.ID)
		}
	}

	if !found {
		t.Error("joined OpenAPI has no GET list operations")
	}
}

func TestListEnvelope(t *testing.T) {
	t.Parallel()

	const (
		object     = "type: object\n"
		required   = "required: [records]\n"
		properties = "properties: {records: {type: array"
	)

	for _, test := range []struct {
		name, schema string
		want         bool
	}{
		{"envelope", object + required + properties + "}}", true},
		{"bare array", "type: array", false},
		{"optional", object + properties + "}}", false},
		{"nullable", object + required + properties + ", nullable: true}}", false},
		{"nullable union", object + required + "properties: {records: {type: [array, 'null']}}", false},
		{"non-empty", object + required + properties + ", minItems: 1}}", false},
	} {
		var schema listSchema

		err := yaml.Unmarshal([]byte(test.schema), &schema)
		if err != nil {
			t.Fatal(err)
		}

		if got := isListEnvelope(schema, nil); got != test.want {
			t.Errorf("%s: isListEnvelope = %t, want %t", test.name, got, test.want)
		}
	}
}
