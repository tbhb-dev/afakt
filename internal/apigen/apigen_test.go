// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/jsonschema-go/jsonschema"

	legacy "encoding/json" // The validator knows exact numbers only as this package's Number.

	"go.tbhb.dev/afakt/internal/apigen"
)

// schemas holds the files of one folder, such as core/v1, under their names.
type schemas = map[string]jsontext.Value

// load reads one JSON file of a folder into value.
func load(t *testing.T, folder, file string, value any) {
	t.Helper()

	data, err := fs.ReadFile(os.DirFS(folder), file)
	if err == nil {
		err = json.Unmarshal(data, value)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// documents returns the published schema and the OpenAPI document of the files as core/v1, with the real lint.json.
func documents(t *testing.T, files schemas) (string, string, error) {
	t.Helper()

	return documentsOf(t, "core/v1", files)
}

// documentsOf is documents for the files as another folder.
func documentsOf(t *testing.T, folder string, files schemas) (string, string, error) {
	t.Helper()

	var lint jsontext.Value

	load(t, "../../api", "lint.json", &lint)

	api := fstest.MapFS{"lint.json": {Data: lint}} //nolint:exhaustruct_v5 // Only the data matters.
	for file, data := range files {
		api[folder+"/"+file] = &fstest.MapFile{Data: data} //nolint:exhaustruct_v5 // Data only.
	}

	published, openapi, err := apigen.Documents(api, folder)

	return string(published), string(openapi), err
}

// merge returns only the published schema.
func merge(t *testing.T, files schemas) (string, error) {
	t.Helper()

	published, _, err := documents(t, files)

	return published, err
}

func TestJoins(t *testing.T) {
	t.Parallel()

	const want = `{"$defs":{"A":{"description":"d","items":{"$ref":"#/$defs/Name"},"maxItems":1,"type":"array"},` +
		`"Name":{"description":"A name.","maxLength":9,"type":"string"}},` +
		`"$id":"https://schemas.afakt.dev/core/v1/schema.json",` +
		`"$schema":"https://json-schema.org/draft/2020-12/schema"}`

	var files schemas

	load(t, "testdata", "joined.json", &files)

	for range 2 { // The same files give the same bytes.
		got, err := merge(t, files)
		if err != nil || got != want {
			t.Errorf("want %s, got %s and %v", want, got, err)
		}
	}
}

// TestAllows uses each shape, default values that look like keywords, and numbers that the validator can't decode.
func TestAllows(t *testing.T) {
	t.Parallel()

	var allowed jsontext.Value

	load(t, "testdata", "allowed.json", &allowed)

	got, openapi, err := documents(t, schemas{typeFile: allowed})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"propertyNames":{"pattern":"^[a-z]{1,8}$"}`,
		`"maximum":9223372036854775807`, `"minimum":-9223372036854775808`, `"enum":[9007199254740991]`,
		`"default":{"$ref":"b.json","required":["x"]}`,
		`{"default":1e400,"description":"d","enum":["1e9999999"],"examples":[1e400],"maxLength":1e1,"type":"string"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %s in %s", want, got)
		}
	}

	// OpenAPI 3.0 has no propertyNames, so the map in that document holds only these keys.
	const labels = `"Labels":{"additionalProperties":{"maxLength":16,"type":"string"},` +
		`"description":"d","maxProperties":2,"type":"object"}`

	if !strings.Contains(openapi, labels) {
		t.Errorf("want %s in %s", labels, openapi)
	}
}

// TestRefuses holds each folder under a part of its error.
func TestRefuses(t *testing.T) {
	t.Parallel()

	var folders map[string]schemas

	load(t, "testdata", "refused_folders.json", &folders)

	for want, files := range folders {
		_, err := merge(t, files)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error with %q, got %v", want, err)
		}
	}
}

// enumDocument is a folder's schema file with one definition.
func enumDocument(folder, definition string) jsontext.Value {
	return jsontext.Value(`{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
		`"$id":"https://schemas.afakt.dev/` + folder + `/a.json","title":"A","$defs":{"A":` + definition + "}}")
}

const serverFolder, eventsFolder = "server/v1", "events/v1"

// An enum in another spelling, the same one deep inside an object, and that one with a marker.
const (
	oldEnum    = `{"description":"d","type":"string","enum":["timed-out"]}`
	nestedEnum = `{"description":"d","type":"object","additionalProperties":false,"properties":` +
		`{"default":{"description":"d","type":"array","maxItems":1,"items":` + oldEnum + `}}}`
	markedEnum = `{"description":"d. Not CamelCase: another standard has it.","type":"string","enum":["timed-out"]}`
)

// Safety: in the server's and the events' folders, no enum value has another spelling than the API's, at any depth.
func TestEnumValuesRefused(t *testing.T) {
	t.Parallel()

	const parameter = `{"/a":{"get":{"operationId":"a","x-afakt-audit":{"records":[],"why":"d"},` +
		`"parameters":[{"name":"a","in":"query","schema":` + oldEnum + `}],` +
		`"responses":{"204":{"description":"d"}}}}}`

	for _, folder := range []string{serverFolder, eventsFolder} {
		for _, spelled := range []string{"timed-out", "timedOut", "Timed_Out", "Timed-Out", "1.0", ""} {
			_, _, err := documentsOf(t, folder, schemas{
				typeFile: enumDocument(folder, strings.Replace(oldEnum, "timed-out", spelled, 1)),
			})
			if err == nil || !strings.Contains(err.Error(), "Not CamelCase") {
				t.Errorf("%s: want %q refused, got %v", folder, spelled, err)
			}
		}

		for name, files := range map[string]schemas{
			"no reason": {typeFile: enumDocument(folder, strings.Replace(oldEnum, `"d"`, `"Not CamelCase: "`, 1))},
			"nested":    {typeFile: enumDocument(folder, nestedEnum)},
			"path":      {typeFile: enumDocument(folder, markedEnum), pathFile: jsontext.Value(parameter)},
		} {
			_, _, err := documentsOf(t, folder, files)
			if err == nil || !strings.Contains(err.Error(), "timed-out") {
				t.Errorf("%s, %s: want a refusal, got %v", folder, name, err)
			}
		}
	}
}

// The API's spelling and a marked value pass, and the guest's API keeps its values, as does what it shares.
func TestEnumValuesAccepted(t *testing.T) {
	t.Parallel()

	spelled := strings.Replace(oldEnum, "timed-out", "TimedOut", 1)

	for folder, definitions := range map[string][]string{
		serverFolder: {spelled, markedEnum},
		eventsFolder: {spelled, markedEnum},
		"guest/v1":   {oldEnum},
		"core/v1":    {oldEnum},
	} {
		for _, definition := range definitions {
			_, _, err := documentsOf(t, folder, schemas{typeFile: enumDocument(folder, definition)})
			if err != nil {
				t.Errorf("%s: %s: %v", folder, definition, err)
			}
		}
	}
}

// Safety: each folder refuses the other folders' case of a field's name, at any depth.
func TestFieldNames(t *testing.T) {
	t.Parallel()

	const flag = `{"description":"d","type":"boolean"}`

	object := func(name, inner string) string {
		return `{"description":"d","type":"object","additionalProperties":false,` +
			`"properties":{"` + name + `":` + inner + `}}`
	}

	for folder, names := range map[string]struct{ allowed, refused []string }{
		"server/v1": {
			[]string{"id", "exitCode", "timeLimitSeconds", "sha256Digest", "launchID", "secretIDs", "idle", "isIdle"},
			[]string{"exit_code", "_meta", "ExitCode", "launchId", "secretIds", "workloadIdAt"},
		},
		"events/v1": {[]string{"specversion", "installationID"}, []string{"installation_id", "installationId"}},
		"guest/v1":  {[]string{"id", "exit_code", "_meta"}, []string{"exitCode"}},
	} {
		check := func(name string, refused bool) {
			for _, definition := range []string{
				object(name, flag),
				object("a", object(name, flag)),
				`{"description":"d","type":"array","maxItems":1,"items":` + object(name, flag) + `}`,
			} {
				source := `{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
					`"$id":"https://schemas.afakt.dev/` + folder + `/a.json","title":"A",` +
					`"$defs":{"A":` + definition + `}}`

				_, _, err := documentsOf(t, folder, schemas{typeFile: []byte(source)})
				if (err != nil) != refused {
					t.Errorf("%s with %s: %v", folder, definition, err)
				}
			}
		}

		for _, name := range names.allowed {
			check(name, false)
		}

		for _, name := range names.refused {
			check(name, true)
		}
	}
}

// TestPaths puts the paths of a folder into its OpenAPI document, and holds each refused paths folder under its
// error, which names the file and the operation.
func TestPaths(t *testing.T) {
	t.Parallel()

	const boolean = `{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
		`"$id":"https://schemas.afakt.dev/core/v1/a.json","title":"A","$defs":{"A":{"description":"d","type":"boolean"}}}`

	var (
		operations jsontext.Value
		folders    map[string]schemas
	)

	load(t, "testdata", "paths.json", &operations)
	load(t, "testdata", "refused_paths.json", &folders)

	_, got, err := documents(t, schemas{typeFile: []byte(boolean), pathFile: operations})
	if err != nil || !strings.Contains(got, `"paths":{"/x":{"get":{"operationId":"a",`) {
		t.Errorf("want the path, got %s and %v", got, err)
	}

	for want, files := range folders {
		files[typeFile] = []byte(boolean)

		_, _, err = documents(t, files)
		if err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("want an error that ends in %q, got %v", want, err)
		}
	}
}

// TestDocuments checks what the generators read: the published schema, and the OpenAPI document with its own
// references and a Go type for an object with no fields.
func TestDocuments(t *testing.T) {
	t.Parallel()

	const (
		source = `{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
			`"$id":"https://schemas.afakt.dev/core/v1/a.json","title":"A","$defs":{` +
			`"A":{"description":"d","type":"array","maxItems":1,"items":{"$ref":"#/$defs/B"}},` +
			`"B":{"description":"d","type":"object","additionalProperties":false,"properties":{}}}}`
		items = `"A":{"description":"d","items":{"$ref":"`
		rest  = `B"},"maxItems":1,"type":"array"},"B":{"additionalProperties":false,"description":"d",` +
			`"properties":{},"type":"object"`
		published = `{"$defs":{` + items + `#/$defs/` + rest + `}},` +
			`"$id":"https://schemas.afakt.dev/core/v1/schema.json",` +
			`"$schema":"https://json-schema.org/draft/2020-12/schema"}`
		components = `{"components":{"schemas":{` + items + `#/components/schemas/` + rest +
			`,"x-go-type":"struct{}"}}},"info":{"title":"core/v1","version":"v1"},"openapi":"3.0.3","paths":{}}`
	)

	var lint jsontext.Value

	load(t, "../../api", "lint.json", &lint)

	api := fstest.MapFS{
		"lint.json":      {Data: lint},           //nolint:exhaustruct_v5 // Only the data matters.
		"core/v1/a.json": {Data: []byte(source)}, //nolint:exhaustruct_v5 // Only the data matters.
	}

	schema, openapi, err := apigen.Documents(api, "core/v1")
	if err != nil || string(schema) != published || string(openapi) != components {
		t.Errorf("want %s and %s, got %s, %s and %v", published, components, schema, openapi, err)
	}
}

// TestGeneratedTypes checks a map and three enums, two of which share a value. The type's
// name is in front of each constant, also of the last, so a new enum with its value renames nothing.
func TestGeneratedTypes(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("enum_names.gen")
	if err != nil {
		t.Fatal(err)
	}

	source := strings.Join(strings.Fields(string(data)), " ")

	for _, want := range []string{
		`type Labels map[string]string`,
		`AlphaShared Alpha = "shared"`, `BetaShared Beta = "shared"`, `GammaAlone Gamma = "alone"`,
	} {
		if !strings.Contains(source, want) {
			t.Errorf("want %s in %s", want, data)
		}
	}
}

// decode reads JSON and keeps each number as written.
func decode(t *testing.T, data []byte) any {
	t.Helper()

	var value any

	decoder := legacy.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	err := decoder.Decode(&value)
	if err != nil {
		t.Fatalf("%s: %v", data, err)
	}

	return value
}

func compile(t *testing.T, lint any) *jsonschema.Resolved {
	t.Helper()

	var schema jsonschema.Schema

	data, err := json.Marshal(lint)
	if err == nil {
		err = schema.UnmarshalJSON(data)
	}

	if err != nil {
		t.Fatal(err)
	}

	rules, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}

	return rules
}

// Taking out a removable keyword of lint.json has to let a case through. A kept one is a note, or groups schemas.
const (
	removable = "$ref anyOf then else items additionalProperties unevaluatedProperties propertyNames " +
		"type const enum pattern minLength minItems uniqueItems minimum maximum exclusiveMaximum"
	kept = "$schema $id title description default allOf"
)

// removals finds each rule under one node of lint.json, and returns how to take it out under the rule's place.
func removals(t *testing.T, node any, place string, found map[string]func()) {
	t.Helper()

	switch node := node.(type) {
	case []any:
		for i, child := range node {
			removals(t, child, place+"/"+strconv.Itoa(i), found)
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(node)) {
			keyword(t, node, key, place+"/"+key, found)
		}
	}
}

// keyword fails on a keyword that it doesn't know, so that no rule stays out of the test.
func keyword(t *testing.T, schema map[string]any, key, place string, found map[string]func()) {
	t.Helper()

	switch drop := slices.Contains(strings.Fields(removable), key); {
	case key == "if": // A condition only chooses.
	case key == "required":
		names(schema, place, found)
	case key == "$defs", key == "properties":
		named, _ := schema[key].(map[string]any)
		for name, child := range named {
			removals(t, child, place+"/"+name, found)
		}
	case !drop && !slices.Contains(strings.Fields(kept), key):
		t.Fatalf("%s: unknown keyword", place)
	default:
		// Without the notes, a shape only refuses more.
		if drop && schema[key] != "#/$defs/notes" {
			found[place] = func() { delete(schema, key) }
		}

		removals(t, schema[key], place, found)
	}
}

// names takes out one required name at a time.
func names(schema map[string]any, place string, found map[string]func()) {
	required, _ := schema["required"].([]any)
	for i, name := range required {
		text, _ := name.(string)
		found[place+"/"+text] = func() { schema["required"] = slices.Delete(slices.Clone(required), i, i+1) }
	}
}

// cases returns the schema files that each break lint.json in one way.
func cases(t *testing.T) []jsontext.Value {
	t.Helper()

	const before = `{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
		`"$id":"https://schemas.afakt.dev/core/v1/a.json","title":"A","$defs":{"A":`

	var documents, definitions []jsontext.Value

	load(t, "testdata", "refused_documents.json", &documents)
	load(t, "testdata", "refused_definitions.json", &definitions)

	documents = slices.Grow(documents, len(definitions))
	for _, a := range definitions {
		documents = append(documents, jsontext.Value(before+string(a)+"}}"))
	}

	return documents
}

func TestEveryRuleRefuses(t *testing.T) {
	t.Parallel()

	var lint jsontext.Value

	load(t, "../../api", "lint.json", &lint)

	texts := cases(t)
	documents := make([]any, 0, len(texts))
	rules := compile(t, decode(t, lint))

	for _, text := range texts {
		document := decode(t, text)
		if rules.Validate(document) == nil {
			t.Errorf("lint.json accepts %s", text)
		}

		documents = append(documents, document)
	}

	all := map[string]func(){}
	removals(t, decode(t, lint), "#", all)

	for _, rule := range slices.Sorted(maps.Keys(all)) {
		changed, found := decode(t, lint), map[string]func(){}
		removals(t, changed, "#", found)
		found[rule]()

		relaxed := compile(t, changed)
		accepts := func(document any) bool { return relaxed.Validate(document) == nil }

		if !slices.ContainsFunc(documents, accepts) {
			t.Errorf("no case needs the rule %s", rule)
		}
	}
}
