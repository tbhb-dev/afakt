// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcue

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/errors"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	typeKey                    = "type"
	badValue       kblint.Name = "page.bad-value"
	badOutline     kblint.Name = "page.bad-outline"
	missingSection kblint.Name = "section.missing"
	partDepth                  = 2 // The labels of a part of the outline: "outline" and its name.
	boundArgs                  = 2 // The arguments of an error about a bound: the value and the bound.
)

var statusKey = regexp.MustCompile(`^(status|x-afakt-.+-status)$`)

// evaluation keeps what the diagnostics of one page or record are derived from.
type evaluation struct {
	selected cue.Value // Doesn't exist when no schema covers the page.
	input    cue.Value
	errs     []errors.Error
}

// diagnosis turns CUE's errors for one page or record into findings.
type diagnosis struct {
	evaluation

	schema   *Schema
	page     *kb.Page
	failures []kblint.Failure
}

// target is the key that an error is about, or the first one that the data lacks above it.
type target struct {
	path  []cue.Selector
	key   string
	value any
	found bool
	err   errors.Error
}

// Check returns the named findings of one page or record, and only reads it.
func (s *Schema) Check(page *kb.Page) []kblint.Failure {
	diag := &diagnosis{evaluation: s.evaluate(page), schema: s, page: page, failures: nil}

	switch {
	case !diag.selected.Exists():
		diag.unknownType()
	case diag.input.Err() != nil:
		diag.keysOfOtherKinds()
	case len(diag.errs) > 0:
		diag.explain()
	}

	if len(diag.failures) == 0 && len(diag.errs) > 0 {
		diag.add(badValue, "", "", "The page doesn't fit its schema: "+diag.errs[0].Error()+".")
	}

	return diag.failures
}

// Kind reads which top-level key holds the status of the page's type.
func (s *Schema) Kind(page *kb.Page) kb.Kind {
	fields := s.selected(page)
	if !fields.Exists() {
		return kb.Kind{StatusKey: ""}
	}

	if !isRecord(page) {
		fields = fields.LookupPath(cue.ParsePath("frontmatter"))
	}

	iter, err := fields.Fields(cue.Optional(true))
	for err == nil && iter.Next() {
		if key := iter.Selector().Unquoted(); statusKey.MatchString(key) {
			return kb.Kind{StatusKey: key}
		}
	}

	return kb.Kind{StatusKey: ""}
}

func (s *Schema) evaluate(page *kb.Page) evaluation {
	result := evaluation{selected: s.selected(page), input: s.input(page), errs: nil}
	if result.selected.Exists() {
		err := result.selected.Unify(result.input).Validate(cue.Concrete(true))
		result.errs = errors.Errors(err)
	}

	return result
}

// selected returns a value that doesn't exist when no schema covers the page.
func (s *Schema) selected(page *kb.Page) cue.Value {
	if isRecord(page) {
		relative, ok := strings.CutPrefix(page.Path, "docs/src/")
		if !ok {
			return cue.Value{}
		}

		folder, _, _ := strings.Cut(relative, "/")

		return s.records[folder]
	}

	if entry, ok := s.pages[page.Type()]; ok {
		return entry
	}

	if s.declared[page.Type()] {
		return s.generic
	}

	return cue.Value{}
}

func isRecord(page *kb.Page) bool { return path.Ext(page.Path) == ".yaml" }

func (s *Schema) input(page *kb.Page) cue.Value { return s.encode(contents(page)) }

// contents returns what the schemas describe: a whole record, or the metadata and outline of a page.
func contents(page *kb.Page) any {
	var data any = page.Data

	if !isRecord(page) {
		headings := make([]any, 0, len(page.Outline.Headings))
		for _, heading := range page.Outline.Headings {
			headings = append(headings, map[string]any{
				"level": heading.Level, "title": heading.Title, "blocks": list(heading.Blocks),
			})
		}

		data = map[string]any{"frontmatter": page.Data, "outline": map[string]any{
			"preamble": list(page.Outline.Preamble), "headings": headings,
		}}
	}

	return data
}

// encode keeps null apart from any value, which would satisfy a required key.
func (s *Schema) encode(data any) cue.Value { return s.ctx.Encode(data, cue.NilIsAny(false)) }

// list keeps an empty list from becoming null.
func list(blocks []string) []string { return append([]string{}, blocks...) }

// add puts a finding at its key or heading, or else at the start of the page.
// A section that no heading follows belongs at the end.
func (d *diagnosis) add(rule kblint.Name, key, got, message string, allowed ...string) {
	span := d.page.Place(key)

	for index, heading := range d.page.Outline.Headings {
		if key == headingKey(index) || key == "outline."+strings.ToLower(heading.Title)+"Blocks" {
			span = heading.At
		}
	}

	if span.End == 0 && rule == missingSection {
		span.Start = max(0, len(d.page.Source)-1)
	}

	span.End = max(span.End, span.Start+1)
	d.failures = append(d.failures, kblint.Failure{
		Rule: rule, Page: d.page.Path, At: span, Key: key, Got: got,
		Message: message, Allowed: allowed, Related: nil,
	})
}

func headingKey(index int) string { return fmt.Sprintf("outline.headings[%d]", index) }

func (d *diagnosis) unknownType() {
	if _, found := d.page.Data[typeKey]; !found {
		d.add("page.missing-key", typeKey, "", "The key type is missing.")

		return
	}

	var types []string
	if !isRecord(d.page) {
		types = slices.AppendSeq(types, maps.Keys(d.schema.pages))
		types = slices.AppendSeq(types, maps.Keys(d.schema.declared))
		slices.Sort(types)
	}

	message := fmt.Sprintf("No schema covers the type %q here.", d.page.Type())
	d.add("page.unknown-type", typeKey, d.page.Type(), message, slices.Compact(types)...)
}

// keysOfOtherKinds finds the first mapping with a key that isn't text, which CUE can't read.
func (d *diagnosis) keysOfOtherKinds() {
	brackets := strings.NewReplacer("[", ".", "]", "")

	for _, key := range slices.Sorted(maps.Keys(d.page.Fields)) {
		if !resolve(d.page.Data, strings.Split(brackets.Replace(key), ".")).found {
			parent := key[:strings.LastIndexByte(key, '.')]
			d.add(badValue, parent, "", parent+" has a key that isn't text. Put quotes around it.")

			return
		}
	}
}

// explain compares the contents with what the schema makes of them when each
// one that has an error could be any value.
func (d *diagnosis) explain() {
	var targets []target

	patched := contents(d.page)

	// An error in the metadata can keep CUE from checking the outline, so look
	// again without the first ones. An unknown key still does.
	for _, options := range [][]cue.Option{{cue.Concrete(true)}, nil} {
		targets = d.targets(targets, patched, options...)
		for _, item := range targets {
			patched = with(patched, item.path, ast.NewIdent("_"))
		}
	}

	fields := d.selected.Unify(d.schema.encode(patched))

	for _, item := range targets {
		want := fields.LookupPath(cue.MakePath(item.path...))
		if !item.found {
			d.missing(item, want)

			continue
		}

		// Without an error of its own, the value only disagrees with another one that's wrong.
		own := d.targets(nil, with(patched, item.path, item.value))
		if len(targets) == 1 || slices.ContainsFunc(own, item.same) {
			d.wrong(item, want)
		}
	}
}

// same reports whether two errors are about one key.
func (t target) same(other target) bool { return t.key == other.key }

// targets adds the key of each error to the known ones, without repeats.
func (d *diagnosis) targets(known []target, data any, options ...cue.Option) []target {
	fields := d.selected.Unify(d.schema.encode(data))

	for _, err := range errors.Errors(fields.Validate(options...)) {
		labels := err.Path()[len(d.selected.Path().Selectors()):]
		if len(labels) > 1 && labels[0] == "outline" { // One finding covers a heading or a list.
			labels = labels[:min(len(labels), partDepth+strings.Count(labels[1], "headings"))]
		}

		// An error about a mapping can stand for a key that's missing in it or further below.
		nearest := resolve(data, labels)
		above := labels[:len(nearest.path)]
		absent := lacking(fields.LookupPath(cue.MakePath(nearest.path...)), nearest.value)
		items := append(make([]target, 0, 1+len(absent)), nearest)

		for _, key := range absent {
			items = append(items, resolve(data, slices.Concat(above, strings.Split(key, "."))))
		}

		for _, item := range items[min(1, len(absent)):] {
			item.key, item.err = strings.TrimPrefix(item.key, "frontmatter."), err
			if item.key != "" && item.key != "frontmatter" &&
				!slices.ContainsFunc(known, item.same) {
				known = append(known, item)
			}
		}
	}

	return known
}

// lacking lists the required keys that a mapping and those in it lack.
func lacking(mapping cue.Value, data any) []string {
	fields, ok := data.(map[string]any)
	if !ok {
		return nil
	}

	absent, _ := keys(mapping)
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		for _, key := range lacking(mapping.LookupPath(cue.MakePath(cue.Str(name).Required())), fields[name]) {
			absent = append(absent, name+"."+key)
		}
	}

	return absent
}

// resolve follows CUE labels to a value, up to a key that's absent or that only the schema has.
func resolve(data any, labels []string) target {
	item := target{path: nil, key: "", value: data, found: true, err: nil}

	for _, label := range labels {
		if strings.HasPrefix(label, "#") || strings.HasPrefix(label, "_") {
			break
		}

		text, err := strconv.Unquote(label)
		if err != nil {
			text = label
		}

		if items, ok := item.value.([]any); ok {
			index, err := strconv.Atoi(text)
			if err != nil || index >= len(items) {
				break
			}

			item.path = append(item.path, cue.Index(index))
			item.key, item.value = fmt.Sprintf("%s[%d]", item.key, index), items[index]

			continue
		}

		fields, _ := item.value.(map[string]any)
		item.path = append(item.path, cue.Str(text))
		item.key = strings.TrimPrefix(item.key+"."+text, ".")

		if item.value, item.found = fields[text]; !item.found {
			break
		}
	}

	return item
}

// with copies the data with another value at the path, unless something above it was replaced.
func with(data any, path []cue.Selector, value any) any {
	if len(path) == 0 {
		return value
	}

	switch node := data.(type) {
	case []any:
		index, copied := path[0].Index(), slices.Clone(node)
		copied[index] = with(node[index], path[1:], value)

		return copied
	case map[string]any:
		name, copied := path[0].Unquoted(), maps.Clone(node)
		copied[name] = with(node[name], path[1:], value)

		return copied
	default:
		return data
	}
}

// missing explains a key that the data lacks. Those of the outline are parts that the schema calculates.
func (d *diagnosis) missing(item target, want cue.Value) {
	part, outline := strings.CutPrefix(item.key, "outline.")
	if level := map[string]string{"sections": "##", "handling": "###"}[part]; outline &&
		level != "" {
		d.sections(part, level)

		return
	}

	if outline {
		format, args := item.err.Msg()
		d.add(badOutline, item.key, "", part+" doesn't fit: "+fmt.Sprintf(format, args...)+".")

		return
	}

	shared := map[bool]cue.Value{true: d.schema.record, false: d.schema.common}[isRecord(d.page)]

	rule := kblint.Name("page.incomplete")
	if item.key == d.schema.Kind(d.page).StatusKey ||
		slices.Contains(lacking(shared, d.page.Data), item.key) {
		rule = "page.missing-key"
	}

	allowed, form := describe(want)
	d.add(rule, item.key, "", "The key "+item.key+" is missing. It has to be "+form+".", allowed...)
}

// wrong explains a value that doesn't fit, or a key that the schema doesn't have.
func (d *diagnosis) wrong(item target, want cue.Value) {
	allowed, form := describe(want)
	rule, got := badValue, line(d.schema.encode(item.value))

	if strings.HasPrefix(item.key, "outline.") {
		rule, form = badOutline, line(want)
	}

	message := item.key + " has to be " + form + ", not " + got + "."
	format, args := item.err.Msg()

	switch bound, bounded := boundOf(args, want); {
	case format == "%s": // The schema's own words.
		message = fmt.Sprintf("%s isn't allowed here: %v.", item.key, args[0])
	case want.Err() != nil && len(args) == 0:
		mapping := cue.MakePath(item.path[:len(item.path)-1]...)
		_, allowed = keys(d.selected.Unify(d.input).LookupPath(mapping))
		rule, message = "page.unknown-key", "The schema has no key "+item.key+"."
	case bounded && len(allowed) == 0:
		message = item.key + " has to fit " + bound + ", not " + got + "."
	case want.Err() != nil:
		message = item.key + " isn't allowed with the other values here. Remove it, or correct them."
	}

	d.add(rule, item.key, strings.Trim(got, `"`), message, allowed...)
}

// boundOf reads the constraint that a value breaks from an error's arguments, unless it's a value.
func boundOf(args []any, want cue.Value) (string, bool) {
	if len(args) < boundArgs {
		return "", false
	}

	_, validator := args[1].(string)
	plain := len(args) == boundArgs && want.Err() == nil && !want.IsConcrete()

	return fmt.Sprint(args[1]), validator || plain
}

// keys lists the keys that a mapping still needs, and all those that it could still have.
func keys(mapping cue.Value) ([]string, []string) {
	var required, unused []string

	iter, err := mapping.Fields(cue.Optional(true))
	for err == nil && iter.Next() {
		selector := iter.Selector()
		if selector.IsConstraint() {
			unused = append(unused, selector.Unquoted())
		}

		if selector.ConstraintType() == cue.RequiredConstraint ||
			!selector.IsConstraint() && !iter.Value().IsConcrete() {
			required = append(required, selector.Unquoted())
		}
	}

	return required, unused
}

// describe returns the values that fit if the schema lists several, and a phrase for them.
func describe(want cue.Value) ([]string, string) {
	if required, _ := keys(want); len(required) > 0 {
		return nil, "a mapping with " + strings.Join(required, ", ")
	}

	var allowed []string

	operator, options := want.Eval().Expr()
	for _, option := range options {
		text, err := option.String()
		if err != nil || operator != cue.OrOp {
			return nil, line(want)
		}

		allowed = append(allowed, text)
	}

	return allowed, fmt.Sprintf("one of %d values", len(allowed))
}

// line writes a value on one line.
func line(value cue.Value) string {
	return strings.Join(strings.Fields(fmt.Sprint(value)), " ")
}

// sections compares the headings of one level with a list in the schema.
func (d *diagnosis) sections(part, level string) {
	var want []string

	_ = d.selected.LookupPath(cue.ParsePath("outline." + part)).Decode(&want)

	titles, found := d.headings(level)
	if len(titles) == 0 && slices.ContainsFunc(d.failures,
		func(failure kblint.Failure) bool { return failure.Rule == missingSection }) {
		return // The section around these is missing too.
	}

	present, key, place := slices.Clone(want), "outline."+part, "at the end of the page"

	for index, title := range slices.Backward(want) {
		if at, ok := found[title]; ok {
			key, place = at, "before "+strconv.Quote(title)

			continue
		}

		present = slices.Delete(present, index, index+1)
		// The loop below reports another title in this place.
		if index >= len(titles) || slices.Contains(want, titles[index]) {
			message := fmt.Sprintf("The section %q is missing. Put it %s.", title, place)
			d.add(missingSection, key, "", message)
		}
	}

	for index, title := range titles {
		if index >= len(present) || title != present[index] {
			d.add(badOutline, found[title], title,
				fmt.Sprintf("The section %q doesn't belong here. The order is %q.", title, want))

			return // Later headings can be out of place only because of this one.
		}
	}
}

// headings returns the titles of one level in order, and the key of each.
func (d *diagnosis) headings(level string) ([]string, map[string]string) {
	var titles []string

	found := make(map[string]string)

	for index, heading := range d.page.Outline.Headings {
		if strings.Repeat("#", heading.Level) == level {
			titles, found[heading.Title] = append(titles, heading.Title), headingKey(index)
		}
	}

	return titles, found
}
