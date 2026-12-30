// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcue

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/token"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

const ruleAttribute = "rule"

// ruleKey is a top-level key of a type, as the path of the type's schema and the key.
type ruleKey struct{ schema, key string }

// ruleNames collects the @rule attributes of the schema files.
// A top-level key of a page or record names the rule for a value that is
// allowed, but isn't the one that follows from the other values.
type ruleNames struct {
	set    *lint.Set
	places []token.Pos // Where each attribute is, in the order of their numbers.
}

// number checks the rule that each attribute in a file names, and gives the
// attribute a number, because a compiled value doesn't say where its attributes are.
func (n *ruleNames) number(file *ast.File) error {
	var err error

	ast.Walk(file, func(node ast.Node) bool {
		attribute, ok := node.(*ast.Attribute)
		if !ok {
			return err == nil
		}

		if key, body := attribute.Split(); key == ruleAttribute && err == nil {
			name, _ := strconv.Unquote(body)

			rule, known := n.set.Get(lint.Name(name))
			if !known || string(rule.Name) != name || rule.Scope() != lint.SchemaScope {
				err = fmt.Errorf(
					"%w: %s: @rule(%s) names no schema rule",
					domain.ErrSchema,
					attribute.Pos(),
					body,
				)
			}

			attribute.Text = fmt.Sprintf("@%s(%q,%d)", ruleAttribute, name, len(n.places))
			n.places = append(n.places, attribute.Pos())
		}

		return false
	}, nil)

	return err
}

// find returns the rule of each key, and refuses an attribute that no page or record can use.
func (n *ruleNames) find(schema *Schema) (map[ruleKey]lint.Name, error) {
	found, unused := make(map[ruleKey]lint.Name), slices.Clone(n.places)
	entries := slices.AppendSeq([]cue.Value{schema.generic}, maps.Values(schema.pages))

	for index, entry := range entries {
		entries[index] = entry.LookupPath(cue.ParsePath("frontmatter"))
	}

	for _, entry := range slices.AppendSeq(entries, maps.Values(schema.records)) {
		iter, err := entry.Fields(cue.Optional(true))
		for err == nil && iter.Next() {
			attribute := iter.Value().Attribute(ruleAttribute)

			name, missing := attribute.String(0)
			if missing != nil {
				continue
			}

			number, _ := attribute.Int(1)
			unused[number] = token.NoPos
			found[ruleKey{entry.Path().String(), iter.Selector().Unquoted()}] = lint.Name(name)
		}
	}

	for _, place := range unused {
		if place != token.NoPos {
			return nil, fmt.Errorf(
				"%w: %s: this @rule has to be the only one at a top-level key of a page or record",
				domain.ErrSchema, place,
			)
		}
	}

	return found, nil
}

// blame returns the rule that the schema names for a key, or the usual one when
// the mistake is there without the other keys too, with the error for that case.
func (d *diagnosis) blame(item target, usual lint.Name) (lint.Name, errors.Error) {
	fields, options := d.selected, []cue.Option{}
	if !isRecord(d.page) {
		fields = fields.LookupPath(cue.ParsePath("frontmatter"))
	}

	key, _, _ := strings.Cut(strings.ReplaceAll(item.key, "[", "."), ".")

	name, ok := d.schema.rules[ruleKey{fields.Path().String(), key}]
	if !ok {
		return usual, item.err
	}

	if !item.found {
		options = append(options, cue.Concrete(true))
	}

	alone := new(domain.Page)
	alone.Path, alone.Data = d.page.Path, maps.Clone(d.page.Data)
	maps.DeleteFunc(alone.Data, func(other string, _ any) bool { return other != key })

	mistakes := d.targets([]target{}, contents(alone), options...)
	if index := slices.IndexFunc(mistakes, item.same); index >= 0 {
		return usual, mistakes[index].err
	}

	return name, item.err
}
