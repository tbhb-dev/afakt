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
	"time"

	"go.tbhb.dev/afakt/internal/apigen"
)

const (
	lintFile  = "lint.json"
	indexFile = "index.yaml"
	index     = "openapi: 3.0.3\npaths:\n  /v1/x:\n    $ref: ./paths/x.yaml\n"
	item      = "get:\n  operationId: x\n  responses:\n    \"200\":\n      description: d\n" +
		"      content:\n        application/json:\n          schema:\n            $ref: ../schemas/A.yaml\n"
	object = "type: object\ndescription: d\nadditionalProperties: false\nproperties:\n  b:\n    $ref: ./B.yaml\n"
	word   = "type: string\ndescription: d\nmaxLength: 1\n"
)

const bundlePathFile, bundleSchemaA, bundleSchemaB = "paths/x.yaml", "schemas/A.yaml", "schemas/B.yaml"

func file(data []byte) *fstest.MapFile {
	return &fstest.MapFile{Data: data, Mode: 0, ModTime: time.Time{}, Sys: nil}
}

// bundled bundles a folder of the files above, with the changes.
func bundled(t *testing.T, changes map[string]string) (string, error) {
	t.Helper()

	lint, err := fs.ReadFile(os.DirFS("../../api"), lintFile)
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		indexFile: index, bundlePathFile: item, bundleSchemaA: object, bundleSchemaB: word,
	}
	maps.Copy(files, changes)

	api := fstest.MapFS{lintFile: file(lint)}

	for name, text := range files {
		if text != "" {
			api["guest/v1/"+name] = file([]byte(text))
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
		"a ref to no file":  {bundleSchemaA, "", "names no type"},
		"no index":          {indexFile, "", indexFile},
		"an empty index":    {indexFile, "# nothing", indexFile},
		"broken YAML":       {bundleSchemaB, "{", "B.yaml"},
		"no path file":      {bundlePathFile, "", "/v1/x"},
		"a path left out":   {"paths/y.yaml", item, "leaves it out"},
		"a ref elsewhere":   {bundlePathFile, "get: {$ref: ../x/A.yaml}", "isn't a file in schemas/"},
		"a schema's ref":    {bundleSchemaA, "$ref: ../paths/x.yaml", "isn't a file in schemas/"},
		"no operationId":    {bundlePathFile, "get: {}", "no operationId"},
		"no description":    {bundlePathFile, "get: {operationId: x, responses: {\"200\": {}}}", "description"},
		"an unbounded text": {bundleSchemaB, "type: string\ndescription: d\n", "maxLength"},
		"a camelCase field": {
			bundleSchemaA,
			"type: object\ndescription: d\nadditionalProperties: false\nproperties:\n  aB:\n    $ref: ./B.yaml\n",
			"aB",
		},
		"a type inside itself": {
			bundleSchemaB,
			"type: array\ndescription: d\nmaxItems: 1\nitems:\n  $ref: ./A.yaml\n",
			"contains itself",
		},
		"a missing type": {bundleSchemaB, "", "names no type"},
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

func TestBundleWithoutItsFiles(t *testing.T) {
	t.Parallel()

	lint, err := fs.ReadFile(os.DirFS("../../api"), lintFile)
	if err != nil {
		t.Fatal(err)
	}

	for name, api := range map[string]fstest.MapFS{
		"no schemas in": {lintFile: file(lint)},
		lintFile:        {"guest/v1/schemas/B.yaml": file([]byte(word))},
	} {
		_, err := apigen.Bundle(api, "guest/v1")
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("want an error with %q, got %v", name, err)
		}
	}
}
