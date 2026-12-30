// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"io/fs"
	"maps"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"go.tbhb.dev/afakt/internal/apigen"
)

const (
	index = "openapi: 3.0.3\npaths:\n  /v1/x:\n    $ref: ./paths/x.yaml\n"
	item  = "get:\n  operationId: x\n  responses:\n    \"200\":\n      description: d\n" +
		"      content:\n        application/json:\n          schema:\n            $ref: ../schemas/A.yaml\n"
	object = "type: object\ndescription: d\nadditionalProperties: false\nproperties:\n  b:\n    $ref: ./B.yaml\n"
	word   = "type: string\ndescription: d\nmaxLength: 1\n"
)

// bundled bundles a folder of the files above, with the changes.
func bundled(t *testing.T, changes map[string]string) (string, error) {
	t.Helper()

	lint, err := fs.ReadFile(os.DirFS("../../api"), "lint.json")
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"index.yaml": index, "paths/x.yaml": item, "schemas/A.yaml": object, "schemas/B.yaml": word,
	}
	maps.Copy(files, changes)

	api := fstest.MapFS{"lint.json": {Data: lint}}

	for name, text := range files {
		if text != "" {
			api["guest/v1/"+name] = &fstest.MapFile{Data: []byte(text)}
		}
	}

	document, err := apigen.Bundle(api, "guest/v1")

	return string(document), err
}

func TestBundleNamesAComponentAfterItsFile(t *testing.T) {
	t.Parallel()

	document, err := bundled(t, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"$ref":"#/components/schemas/A"`, `"$ref":"#/components/schemas/B"`, `"operationId":"x"`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("the document lacks %s:\n%s", want, document)
		}
	}
}

func TestBundleRefuses(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ file, text, want string }{
		"a ref to no file":  {"schemas/A.yaml", "", "names no type"},
		"no index":          {"index.yaml", "", "index.yaml"},
		"an empty index":    {"index.yaml", "# nothing", "index.yaml"},
		"broken YAML":       {"schemas/B.yaml", "{", "B.yaml"},
		"no path file":      {"paths/x.yaml", "", "/v1/x"},
		"a path left out":   {"paths/y.yaml", item, "leaves it out"},
		"a ref elsewhere":   {"paths/x.yaml", "get: {$ref: ../x/A.yaml}", "isn't a file in schemas/"},
		"a schema's ref":    {"schemas/A.yaml", "$ref: ../paths/x.yaml", "isn't a file in schemas/"},
		"no operationId":    {"paths/x.yaml", "get: {}", "no operationId"},
		"no description":    {"paths/x.yaml", "get: {operationId: x, responses: {\"200\": {}}}", "description"},
		"an unbounded text": {"schemas/B.yaml", "type: string\ndescription: d\n", "maxLength"},
		"a camelCase field": {
			"schemas/A.yaml",
			"type: object\ndescription: d\nadditionalProperties: false\nproperties:\n  aB:\n    $ref: ./B.yaml\n",
			"aB",
		},
		"a type inside itself": {
			"schemas/B.yaml",
			"type: array\ndescription: d\nmaxItems: 1\nitems:\n  $ref: ./A.yaml\n",
			"contains itself",
		},
		"a missing type": {"schemas/B.yaml", "", "names no type"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := bundled(t, map[string]string{test.file: test.text})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("want an error with %q, got %v", test.want, err)
			}
		})
	}
}

// The guest's own files keep the rules.
func TestBundleTheGuestsAPI(t *testing.T) {
	t.Parallel()

	_, err := apigen.Bundle(os.DirFS("../../api"), "guest/v1")
	if err != nil {
		t.Fatal(err)
	}
}
