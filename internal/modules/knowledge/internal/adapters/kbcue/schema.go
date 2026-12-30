// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kbcue compiles CUE knowledge base schemas from snapshot data.
package kbcue

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/parser"

	app "go.tbhb.dev/afakt/internal/modules/knowledge/internal/app"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

const typesFile = "rules/docs/schemas/frontmatter.schema.json"

// Schema holds a compiled knowledge base schema package and its dispatch tables.
// It is not safe for concurrent use, so each worker compiles its own.
type Schema struct {
	ctx            *cue.Context
	generic        cue.Value
	common, record cue.Value // What each page and each record has.
	pages, records map[string]cue.Value
	relations      []string
	declared       map[string]bool
	rules          map[ruleKey]lint.Name
}

// Schemas compiles schema files. Each schema has its own CUE context, because a
// context isn't safe for several goroutines.
type Schemas struct{}

// Compile parses the supplied schema sources in sorted order without touching disk.
//
//nolint:ireturn // The use case declares the schema that it checks pages with.
func (Schemas) Compile(files domain.Files, set *lint.Set) (app.Schema, error) {
	schema, err := compileFiles(files.Data, set)
	if err != nil {
		return nil, err
	}

	return schema, nil
}

func compileFiles(files map[string][]byte, set *lint.Set) (*Schema, error) {
	cueNames, declared, err := readInputs(files)
	if err != nil {
		return nil, err
	}

	inst, named := build.NewContext().NewInstance("", nil), ruleNames{set: set, places: nil}

	for _, name := range cueNames {
		file, parseErr := parser.ParseFile(name, files[name], parser.ParseComments)
		if parseErr != nil {
			return nil, located(parseErr)
		}

		err = named.number(file)
		if err != nil {
			return nil, err
		}

		err = inst.AddSyntax(file)
		if err != nil {
			return nil, located(err)
		}
	}

	ctx := cuecontext.New()
	root := ctx.BuildInstance(inst)

	err = root.Err()
	if err != nil {
		return nil, located(err)
	}

	schema, err := buildSchema(ctx, root, declared)
	if err != nil {
		return nil, err
	}

	schema.rules, err = named.find(schema)

	return schema, err
}

// located puts the first place in a file that CUE's error has before its
// message, because the hook's answer leaves out the end of a long one.
func located(err error) error {
	for _, item := range errors.Errors(err) {
		if places := errors.Positions(item); len(places) > 0 {
			return fmt.Errorf("%w: %s: %w", domain.ErrSchema, places[0], err)
		}
	}

	return fmt.Errorf("%w: %w", domain.ErrSchema, err)
}

func readInputs(files map[string][]byte) ([]string, map[string]bool, error) {
	var cueNames []string

	for name := range files {
		if path.Ext(name) == ".cue" {
			cueNames = append(cueNames, name)
		} else if name != typesFile {
			return nil, nil, fmt.Errorf("%w: unexpected schema file %q", domain.ErrSchema, name)
		}
	}

	jsonData, ok := files[typesFile]
	if len(cueNames) == 0 || !ok {
		return nil, nil, fmt.Errorf("%w: missing CUE sources or %s", domain.ErrSchema, typesFile)
	}

	var doc struct {
		Properties struct {
			Type struct {
				Enum []string `json:"enum"`
			} `json:"type"`
		} `json:"properties"`
	}

	err := json.Unmarshal(jsonData, &doc)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: parse %s: %w", domain.ErrSchema, typesFile, err)
	}

	enum := doc.Properties.Type.Enum
	if len(enum) == 0 || slices.Contains(enum, "") {
		return nil, nil, fmt.Errorf(
			"%w: %s has invalid properties.type.enum", domain.ErrSchema, typesFile,
		)
	}

	declared := make(map[string]bool, len(enum))

	for _, name := range enum {
		declared[name] = true
	}

	slices.Sort(cueNames)

	return cueNames, declared, nil
}

func buildSchema(ctx *cue.Context, root cue.Value, declared map[string]bool) (*Schema, error) {
	generic := root.LookupPath(cue.MakePath(cue.Str("generic")))
	if !generic.Exists() {
		return nil, fmt.Errorf("%w: generic is missing", domain.ErrSchema)
	}

	err := generic.Validate()
	if err != nil {
		return nil, located(err)
	}

	pages, err := extractMap(root, "pages")
	if err != nil {
		return nil, err
	}

	if _, ok := pages["Index"]; !ok {
		return nil, fmt.Errorf("%w: pages missing explicit entry \"Index\"", domain.ErrSchema)
	}

	records, err := extractMap(root, "records")
	if err != nil {
		return nil, err
	}

	relations, err := extractMap(root, "relations")
	if err != nil {
		return nil, err
	}

	common := root.LookupPath(cue.ParsePath("#Common"))
	record := root.LookupPath(cue.ParsePath("#Record"))

	if !common.Exists() || !record.Exists() {
		return nil, fmt.Errorf("%w: #Common or #Record is missing", domain.ErrSchema)
	}

	return &Schema{
		ctx: ctx, generic: generic, common: common, record: record, pages: pages, records: records,
		relations: slices.Sorted(maps.Keys(relations)), declared: declared, rules: nil,
	}, nil
}

func extractMap(root cue.Value, field string) (map[string]cue.Value, error) {
	table := root.LookupPath(cue.MakePath(cue.Str(field)))

	err := table.Err()
	if err != nil {
		return nil, located(err)
	}

	if table.Kind() != cue.StructKind {
		return nil, fmt.Errorf("%w: %s must be a struct", domain.ErrSchema, field)
	}

	iter, err := table.Fields()
	if err != nil {
		return nil, located(err)
	}

	entries := make(map[string]cue.Value)

	for iter.Next() {
		name, val := iter.Selector().Unquoted(), iter.Value()

		err = val.Validate()
		if err != nil {
			return nil, located(err)
		}

		entries[name] = val
	}

	return entries, nil
}

// Relations returns the sorted names of the relations that the schema declares.
func (s *Schema) Relations() []string { return slices.Clone(s.relations) }
