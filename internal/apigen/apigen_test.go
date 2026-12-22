// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"go.tbhb.dev/afakt/internal/apigen"
)

const (
	head = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://schemas.afakt.dev/core/v1/a.json",` +
		`"title":"A","$defs":{`
	name  = `"Name":{"description":"A name.","type":"string","maxLength":9}`
	fileA = "a.json"
	fileB = "b.json"
	note  = "description"
)

func mapFile(data []byte) *fstest.MapFile {
	return &fstest.MapFile{Data: data} //nolint:exhaustruct_v5 // Only the data matters.
}

// folder builds an api/ tree with the real lint.json and the given files of core/v1.
func folder(t *testing.T, files map[string]string) fstest.MapFS {
	t.Helper()

	lint, err := os.ReadFile("../../api/lint.json")
	if err != nil {
		t.Fatal(err)
	}

	api := fstest.MapFS{"lint.json": mapFile(lint)}
	for file, data := range files {
		api["core/v1/"+file] = mapFile([]byte(data))
	}

	return api
}

func TestJoins(t *testing.T) {
	t.Parallel()

	api := folder(t, map[string]string{
		fileA: head + `"A":{"description":"d","type":"array","maxItems":1,"items":{"$ref":"b.json#/$defs/Name"}}}}`,
		fileB: strings.Replace(head, fileA, fileB, 1) + name + "}}",
	})

	got, err := apigen.Definitions(api, "core/v1", "#/components/schemas/")
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"A": map[string]any{
			note: "d", "type": "array", "maxItems": 1.0,
			"items": map[string]any{"$ref": "#/components/schemas/Name"},
		},
		"Name": map[string]any{note: "A name.", "type": "string", "maxLength": 9.0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestRefuses(t *testing.T) {
	t.Parallel()

	for want, definition := range map[string]string{
		"maxLength":            `"A":{"description":"d","type":"string"}`,
		"maximum":              `"A":{"description":"d","type":"integer","minimum":0}`,
		"maxItems":             `"A":{"description":"d","type":"array","items":{"$ref":"#/$defs/Name"}}`,
		"additionalProperties": `"A":{"description":"d","type":"object","properties":{}}`,
		note:                   `"A":{"type":"boolean"}`,
		"properties/b": `"A":{"description":"d","type":"object","additionalProperties":false,` +
			`"properties":{"b":{"type":"boolean"}}}`,
		"oneOf":          `"A":{"description":"d","type":"boolean","oneOf":[{}]}`,
		"propertyName":   `"a-b":{"description":"d","type":"boolean"}`,
		"does not match": `"A":{"description":"d","type":"string","maxLength":9,"pattern":"a"}`,
		"regex":          `"A":{"description":"d","type":"string","maxLength":9,"pattern":"^(?=a)"}`,
		"not found":      `"A":{"$ref":"#/$defs/Nobody","description":"d"}`,
		fileB:            `"A":{"$ref":"b.json#/$defs/B","description":"d"}`,
	} {
		api := folder(t, map[string]string{fileA: head + name + "," + definition + "}}"})

		_, err := apigen.Definitions(api, "core/v1", "#/$defs/")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want an error with %q, got %v", definition, want, err)
		}
	}
}

func TestRefusesFolders(t *testing.T) {
	t.Parallel()

	for want, files := range map[string]map[string]string{
		"two files define Name": {
			fileA: head + name + "}}",
			fileB: strings.Replace(head, fileA, fileB, 1) + name + "}}",
		},
		"$id must be":   {fileB: head + name + "}}"},
		"no schemas in": {},
	} {
		_, err := apigen.Definitions(folder(t, files), "core/v1", "#/$defs/")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error with %q, got %v", want, err)
		}
	}
}
