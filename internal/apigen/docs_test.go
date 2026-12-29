// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The docs site shows the examples and the x-afakt-relations of the schema files. These tests check both.

package apigen_test

import (
	"encoding/json/jsontext"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"go.yaml.in/yaml/v3"

	legacy "encoding/json" // The validator knows exact numbers only as this package's Number.

	"go.tbhb.dev/afakt/internal/apigen"
)

const (
	address  = "https://schemas.afakt.dev/"
	relation = "x-afakt-relations"
)

func mapFile(data []byte) *fstest.MapFile {
	return &fstest.MapFile{Data: data, Mode: 0, ModTime: time.Time{}, Sys: nil}
}

// nodes visits a schema file and every schema in it, each with its place as a JSON pointer.
func nodes(node any, place string, visit func(place string, schema map[string]any)) {
	schema, _ := node.(map[string]any)
	visit(place, schema)

	for _, keyword := range []string{"$defs", "properties"} {
		named, _ := schema[keyword].(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(named)) {
			nodes(named[name], place+"/"+keyword+"/"+name, visit)
		}
	}

	if items, ok := schema["items"]; ok {
		nodes(items, place+"/items", visit)
	}
}

// fits checks a value against the schema at ref, which is one of the sources or a part of one.
func fits(sources map[string]*jsonschema.Schema, ref string, value any) error {
	root := new(jsonschema.Schema)
	root.Ref = ref

	var options jsonschema.ResolveOptions

	options.Loader = func(file *url.URL) (*jsonschema.Schema, error) {
		source, ok := sources[file.String()]
		if !ok {
			return nil, fmt.Errorf("no schema file is %s: %w", file, fs.ErrNotExist)
		}

		return source.CloneSchemas(), nil
	}

	resolved, err := root.Resolve(&options)
	if err != nil {
		return fmt.Errorf("resolve: %w", err)
	}

	err = resolved.Validate(value)
	if err != nil {
		return fmt.Errorf("doesn't fit: %w", err)
	}

	return nil
}

// form says why a target with or without a # can't be named, or nothing. A path names a page of the docs, a
// requirement or a constraint by its file, and a rule by its file, then # and its ID, as links in pages do.
func form(target string, anchored bool) string {
	under := func(folder string, extensions ...string) bool {
		return strings.HasPrefix(target, "docs/src/"+folder+"/") &&
			slices.Contains(extensions, path.Ext(target))
	}

	// The site leaves out Markdown files that start with an underscore.
	page := under("content/docs", ".md", ".mdx") && !strings.HasPrefix(path.Base(target), "_")
	rules := under("rules", ".yaml")

	switch {
	case !page && !rules && !under("requirements", ".yaml") && !under("constraints", ".yaml"):
		return "names no page, rule, requirement or constraint"
	case rules != anchored:
		return "only a rule has a #, before its ID"
	default:
		return ""
	}
}

// targetFault says why a path of see-also in the schema file leads nowhere, or nothing.
func targetFault(repo fs.FS, file, link string) string {
	relative, rule, anchored := strings.Cut(link, "#")
	target := path.Join(path.Dir(file), relative)

	fault := form(target, anchored)
	if fault != "" {
		return fault
	}

	data, err := fs.ReadFile(repo, target)
	if err != nil {
		return "there is no " + target
	}

	if !anchored {
		return ""
	}

	var records map[string]any

	err = yaml.Unmarshal(data, &records)
	if err != nil {
		return err.Error()
	}

	rules, _ := records["x-afakt-rules"].(map[string]any)
	if _, ok := rules[rule]; !ok {
		return target + " has no rule " + rule
	}

	return ""
}

// parsed returns the files under their addresses for the validator, and under their names with each number as written.
func parsed(
	t *testing.T,
	repo fs.FS,
	files []string,
) (map[string]*jsonschema.Schema, map[string]any) {
	t.Helper()

	sources, documents := map[string]*jsonschema.Schema{}, map[string]any{}

	for _, file := range files {
		data, err := fs.ReadFile(repo, file)
		source := new(jsonschema.Schema)

		if err == nil {
			err = source.UnmarshalJSON(data)
		}

		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}

		sources[address+strings.TrimPrefix(file, "api/")] = source
		documents[file] = decode(t, data)
	}

	return sources, documents
}

// nodeFaults returns what's wrong with the examples and relations of one schema, at place in file.
func nodeFaults(
	repo fs.FS,
	sources map[string]*jsonschema.Schema,
	file, place string,
	schema map[string]any,
) []string {
	var faults []string

	examples, _ := schema["examples"].([]any)
	for i, example := range examples {
		err := fits(sources, address+strings.TrimPrefix(file, "api/")+"#"+place, example)
		if err != nil {
			faults = append(faults, fmt.Sprintf("%s: %s/examples/%d: %v", file, place, i, err))
		}
	}

	relations, _ := schema[relation].(map[string]any)
	links, _ := relations["see-also"].([]any)

	for i, value := range links {
		link, _ := value.(string)
		if fault := targetFault(repo, file, link); fault != "" {
			faults = append(faults, fmt.Sprintf("%s: %s/%s/see-also/%d: %s: %s",
				file, place, relation, i, link, fault))
		}
	}

	return faults
}

// docsFaults returns what's wrong with the examples and relations of each api/*/v*/*.json in repo. Each fault starts
// with the file and the place in it.
func docsFaults(t *testing.T, repo fs.FS) []string {
	t.Helper()

	files, err := fs.Glob(repo, "api/*/v*/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no schema files: %v", err)
	}

	sources, documents := parsed(t, repo, files)

	var faults []string

	for _, file := range files {
		nodes(documents[file], "", func(place string, schema map[string]any) {
			faults = append(faults, nodeFaults(repo, sources, file, place, schema)...)
		})
	}

	return faults
}

func TestExamplesAndRelations(t *testing.T) {
	t.Parallel()

	for _, fault := range docsFaults(t, os.DirFS("../..")) {
		t.Error(fault)
	}
}

// TestExamplesAndRelationsFaults holds each fault of a small repository under its start.
func TestExamplesAndRelationsFaults(t *testing.T) {
	t.Parallel()

	var cases struct {
		Files  map[string]jsontext.Value `json:"files"`
		Faults []string                  `json:"faults"`
	}

	load(t, "testdata", "docs_faults.json", &cases)

	repo := fstest.MapFS{}
	for name, data := range cases.Files {
		repo[name] = mapFile(data)
	}

	got := docsFaults(t, repo)
	if !slices.EqualFunc(got, cases.Faults, strings.HasPrefix) {
		t.Errorf("want %q, got %q", cases.Faults, got)
	}
}

// annotate returns a schema file with both keywords on every schema in it. Their values look like what apigen
// reads, so that it has to leave them alone.
func annotate(t *testing.T, data []byte) []byte {
	t.Helper()

	document := decode(t, data)
	nodes(document, "", func(place string, schema map[string]any) {
		if place != "" { // The root takes neither, like description.
			schema["examples"] = []any{map[string]any{"$ref": "nothing"}}
			schema[relation] = map[string]any{"see-also": []any{"../nothing.md"}}
		}
	})

	changed, err := legacy.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}

	return changed
}

// annotatedAPI returns the files of api/ that apigen reads, with every schema file annotated.
func annotatedAPI(t *testing.T, api fs.FS) fstest.MapFS {
	t.Helper()

	annotated := fstest.MapFS{}

	for _, pattern := range []string{"*.json", "*/v*/paths/*.json", "*/v*/*.json"} {
		names, err := fs.Glob(api, pattern)
		if err != nil || len(names) == 0 {
			t.Fatalf("no %s: %v", pattern, err)
		}

		for _, name := range names {
			data, err := fs.ReadFile(api, name)
			if err != nil {
				t.Fatal(err)
			}

			if pattern == "*/v*/*.json" {
				data = annotate(t, data)
			}

			annotated[name] = mapFile(data)
		}
	}

	return annotated
}

// TestDocsKeywordsAreNotGenerated gives every schema of every folder both keywords, which lint.json has to accept,
// and gets the same bytes. The Go types come from the OpenAPI document alone.
func TestDocsKeywordsAreNotGenerated(t *testing.T) {
	t.Parallel()

	api := os.DirFS("../../api")

	folders, err := fs.Glob(api, "*/v*")
	if err != nil || len(folders) == 0 {
		t.Fatalf("no folders: %v", err)
	}

	annotated := annotatedAPI(t, api)

	for _, folder := range folders {
		schema, openapi, err := apigen.Documents(api, folder)
		if err != nil {
			t.Fatal(err)
		}

		gotSchema, gotOpenAPI, err := apigen.Documents(annotated, folder)

		same := string(gotSchema) == string(schema) && string(gotOpenAPI) == string(openapi)
		if err != nil || !same {
			t.Errorf("%s: the keywords changed the generated files: %v", folder, err)
		}
	}
}
