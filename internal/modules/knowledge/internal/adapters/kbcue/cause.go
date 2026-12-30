// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcue

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
)

// report adds a finding for each target. The keys that the data has come first,
// because a mistyped one stands for a missing one.
func (d *diagnosis) report(targets []target, patched any) {
	fields := d.selected.Unify(d.schema.encode(patched))
	fits := func(item target) cue.Value {
		data := with(patched, item.path, ast.NewIdent("_"))

		return d.selected.Unify(d.schema.encode(data)).LookupPath(cue.MakePath(item.path...))
	}

	for _, item := range targets {
		// Without an error of its own, the value only disagrees with another one that's wrong.
		if item.found && !d.beforeTitle(item, fields) && (len(targets) == 1 ||
			slices.ContainsFunc(d.targets([]target{}, with(patched, item.path, item.value)), item.same)) {
			d.wrong(item, fits(item))
		}
	}

	for _, item := range targets {
		if !item.found && !d.mistyped(item.key) {
			d.missing(item, fits(item))
		}
	}
}

// keysOfOtherKinds finds the first mapping with a key that isn't text, which CUE can't read.
func (d *diagnosis) keysOfOtherKinds(data any, key string) bool {
	switch node := data.(type) {
	case map[any]any:
		d.add(badValue, key, "", key+" has a key that isn't text. Put quotes around it.")

		return true
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(node)) {
			if d.keysOfOtherKinds(node[name], strings.TrimPrefix(key+"."+name, ".")) {
				return true
			}
		}
	case []any:
		for index, item := range node {
			if d.keysOfOtherKinds(item, fmt.Sprintf("%s[%d]", key, index)) {
				return true
			}
		}
	}

	return false
}

// untitled reports whether the page doesn't start with its title.
func (d *diagnosis) untitled() bool {
	headings := d.page.Outline.Headings

	return len(headings) == 0 || headings[0].Level != 1
}

// titled puts the title from the body into the metadata if it fits there,
// because some schemas look at the outline only when there's a title.
func (d *diagnosis) titled(data any, path []cue.Selector) any {
	if d.untitled() {
		return data
	}

	guess := with(data, path, d.page.Outline.Headings[0].Title)
	if d.selected.Unify(d.schema.encode(guess)).LookupPath(cue.MakePath(path...)).Err() != nil {
		return data
	}

	return guess
}

// beforeTitle reports whether text is only in the wrong place because the title below it is missing.
func (d *diagnosis) beforeTitle(item target, fields cue.Value) bool {
	level, _ := fields.LookupPath(cue.ParsePath("outline.headings[0].level")).Int64()

	return item.key == "outline.preamble" && level == 1 && d.untitled()
}

// mistyped reports whether an unknown key probably stands for the missing one, and names that one there.
func (d *diagnosis) mistyped(missing string) bool {
	name := missing[strings.LastIndexByte(missing, '.')+1:]

	for index, failure := range d.failures {
		wrong := differing(failure.Key, missing)
		if failure.Rule == unknownKey && wrong <= typoLength && wrong*typoLength < len(name) {
			d.failures[index].Allowed = []string{name}

			return true
		}
	}

	return false
}

// differing counts the bytes between those that both texts start and end with, in the longer one.
func differing(one, other string) int {
	for one != "" && other != "" && one[0] == other[0] {
		one, other = one[1:], other[1:]
	}

	for one != "" && other != "" && one[len(one)-1] == other[len(other)-1] {
		one, other = one[:len(one)-1], other[:len(other)-1]
	}

	return max(len(one), len(other))
}
