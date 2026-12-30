// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"go.tbhb.dev/afakt/internal/apigen"
)

const (
	rulesFile = "lint.json"
	schemaA   = "g/v1/schemas/A.yaml"
	noFile    = "there's no such file"
	planting  = "g/v1"
	dataGroup = "secrets/v1"
	unlisted  = "isn't in the joined file"
)

// planted is the group g/v1, which takes a response from common, which takes a schema.
func planted(change, text string) fstest.MapFS {
	lint, err := os.ReadFile("../../api/" + rulesFile)
	if err != nil {
		panic(err)
	}

	files := fstest.MapFS{rulesFile: mapFile(lint)}

	for name, content := range map[string]string{
		"g/v1/index.yaml": "paths: {/a: {$ref: ./paths/a.yaml}}",
		"g/v1/paths/a.yaml": `x: [{$ref: ../schemas/A.yaml}, {$ref: "#/x"}, ` +
			"{$ref: ../../../common/v1/responses/P.yaml}]",
		schemaA:                        "type: string",
		"common/v1/responses/P.yaml":   "schema: {$ref: ../schemas/Error.yaml}",
		"common/v1/schemas/Error.yaml": "type: boolean",
		change:                         text,
	} {
		files[name] = mapFile([]byte(content))
	}

	return files
}

// A schema of another folder gets that folder's type, also one that only a response of it refers to.
func TestOverlay(t *testing.T) {
	t.Parallel()

	got, err := apigen.Overlay(planted("other", ""), "g/v1")
	if err != nil || !strings.Contains(string(got), `"target":"$.components.schemas.Error"`) ||
		!strings.Contains(
			string(got),
			`"common.Error"`,
		) || strings.Contains(string(got), "schemas.A") {
		t.Errorf("got %s, %v", got, err)
	}

	for _, test := range []struct{ file, text, want string }{
		{schemaA, "$ref: ./Gone.yaml", noFile + ": fix that $ref"},
		{schemaA, "$ref: ./Error.yaml", noFile},
		{"g/v1/schemas/Error.yaml", "type: boolean", "isn't in the joined file: list it"},
		{schemaA, "$ref: ../../../common/v1/schemas/A.yaml", noFile},
		{"g/v1/paths/a.yaml", "[{$ref: ../schemas/A.yaml}, {$ref: ../responses/P.yaml}, " +
			"{$ref: ../../../common/v1/responses/P.yaml}]", noFile},
		{"common/v1/responses/P.yaml", "schema: {$ref: ../../../g/v1/schemas/A.yaml}", ""},
		{"common/v1/schemas/Error.yaml", "$ref: ../../../g/v1/responses/P.yaml", noFile},
		{schemaA, "$ref: ../../../common/v1/schemas/Error.yaml", ""},
	} {
		_, err = apigen.Overlay(planted(test.file, test.text), "g/v1")
		if (err == nil) != (test.want == "") ||
			err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got %v, want %q", test.text, err, test.want)
		}
	}
}

func TestOverlayUnlisted(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ group, file, want string }{
		{planting, "g/v1/A.yaml", unlisted},
		{planting, "g/v1/schemas/deeper/A.yaml", unlisted},
		{planting, "g/v1/schemas/A.json", unlisted},
		{planting, "g/v1/data/A.json", unlisted},
		{planting, "g/v1/openapi.yaml", ""},
		{planting, "g/v1/BUILD.bazel", ""},
		{dataGroup, "secrets/v1/data/A.json", ""},
		{dataGroup, "secrets/v1/data2/A.json", unlisted},
		{dataGroup, "secrets/v1/schemas/A.json", unlisted},
	} {
		files := planted(test.file, "{}")
		files[test.group+"/index.yaml"] = mapFile([]byte("paths: {}"))

		if test.group == planting {
			files["g/v1/index.yaml"] = mapFile([]byte("paths: {/a: {$ref: ./paths/a.yaml}}"))
		}

		_, err := apigen.Overlay(files, test.group)
		if (err == nil) != (test.want == "") ||
			err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got %v, want %q", test.file, err, test.want)
		}
	}
}

// A raw object gets the Go type that keeps its bytes, wherever it is in a schema of the group.
// A writeOnly raw object gets common.HiddenJSON so printed and logged requests hide its value.
func TestOverlayRawObjects(t *testing.T) {
	t.Parallel()

	got, err := apigen.Overlay(
		planted(schemaA, "{type: object, additionalProperties: false, properties: "+
			"{b: {type: array, items: {type: object, additionalProperties: true}}, "+
			"c: {type: object, additionalProperties: true, writeOnly: true}}}"),
		"g/v1",
	)
	if err != nil ||
		!strings.Contains(string(got), `"target":"$.components.schemas.A.properties.b.items"`) ||
		!strings.Contains(string(got), `"x-go-type":"jsontext.Value"`) ||
		!strings.Contains(string(got), `"target":"$.components.schemas.A.properties.c"`) ||
		!strings.Contains(string(got), `"x-go-type":"common.HiddenJSON"`) {
		t.Errorf("got %s, %v", got, err)
	}
}

func TestOverlayNames(t *testing.T) {
	t.Parallel()

	files := planted("g/v1/schemas/Error.yaml", "type: boolean")
	files["g/v1/paths/a.yaml"] = mapFile([]byte(
		"[{$ref: ../schemas/A.yaml}, {$ref: ../schemas/Error.yaml}, {$ref: ../../../common/v1/schemas/Error.yaml}]",
	))

	_, err := apigen.Overlay(files, "g/v1")
	if err == nil || !strings.Contains(err.Error(), "are both Error in the joined file") {
		t.Errorf("two files with one name: %v", err)
	}
}

// The joined schemas pass by the rules of lint.json, and each change to them fails.
func TestLint(t *testing.T) {
	t.Parallel()

	const joined = `components:
  schemas:
    A: {description: A., type: object, additionalProperties: false, properties: {b: {$ref: "#/components/schemas/B"}}}
    B: {description: B., type: string, maxLength: 1}
`

	for _, test := range []struct{ old, new, want string }{
		{"", "", ""},
		{"description: B., ", "", "breaks api/lint.json"},
		{", maxLength: 1", "", "breaks api/lint.json"},
		{"{b: {", "{b_c: {", `the field "b_c"`},
		{"type: string, maxLength: 1", `$ref: "#/components/schemas/A"`, "contains itself"},
		{"components:", "components: [", "read the joined file"},
	} {
		err := apigen.Lint(
			planted("other", ""),
			"g/v1",
			[]byte(strings.Replace(joined, test.old, test.new, 1)),
		)
		if (err == nil) != (test.want == "") ||
			err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%q for %q: got %v, want %q", test.new, test.old, err, test.want)
		}
	}
}
