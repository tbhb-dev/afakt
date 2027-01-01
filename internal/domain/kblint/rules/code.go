// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rules

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// codeRules describes the findings about names and tests that pages expect in files.
func codeRules() []kblint.Rule {
	return []kblint.Rule{
		{
			Name: "name.missing", Level: kblint.Error, Missing: false, Gone: true,
			Summary: "A page names code that its file doesn't have.",
			Why:     "The page leads its reader to the wrong file.",
			Fix:     "Name the file that has it now, or remove the name.",
			Check:   kblint.CorpusCheck(checkNames),
		},
		{
			Name: "test.missing", Level: kblint.Error, Missing: false, Gone: true,
			Summary: "A page names a test that isn't there.",
			Why:     "The page claims a check that nothing runs.",
			Fix:     "Name the test's file and name, or remove the entry.",
			Check:   kblint.CorpusCheck(checkTests),
		},
	}
}

// reference is a place where a page expects a name in a file of the repository.
type reference struct{ key, file, name string }

// codeNames lists each name under x-afakt-code with its file.
func codeNames(p *kb.Page) []reference {
	var found []reference

	entries, _ := p.Data["x-afakt-code"].([]any)
	for index, entry := range entries {
		fields, _ := entry.(map[string]any)
		file, _ := fields["file"].(string)
		names, _ := fields["names"].([]any)

		for j, value := range names {
			if name, ok := value.(string); ok {
				key := fmt.Sprintf("x-afakt-code[%d].names[%d]", index, j)
				found = append(found, reference{key: key, file: file, name: name})
			}
		}
	}

	return found
}

// testsIn lists each test of the form FILE#NAME, wherever a page has one.

func testsIn(key string, value any) []reference {
	var found []reference

	switch value := value.(type) {
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(value)) {
			below := strings.TrimPrefix(key+"."+name, ".")
			text, _ := value[name].(string)

			if file, test, ok := strings.Cut(text, "#"); ok && name == "test" {
				found = append(found, reference{key: below, file: file, name: test})
			}

			found = append(found, testsIn(below, value[name])...)
		}
	case []any:
		for i, element := range value {
			found = append(found, testsIn(fmt.Sprintf("%s[%d]", key, i), element)...)
		}
	}

	return found
}

// NamedFiles lists, in order, the files of the view in which pages expect a name.
func NamedFiles(c *kb.Corpus) []string {
	var files []string

	for _, page := range c.Pages {
		for _, ref := range slices.Concat(codeNames(page), testsIn("", page.Data)) {
			if c.HasFile(ref.file) && !strings.HasSuffix(ref.file, "/") {
				files = append(files, ref.file)
			}
		}
	}

	slices.Sort(files)

	return slices.Compact(files)
}

func checkNames(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
	for _, ref := range codeNames(page) {
		// A file that's gone is for path.missing to report.
		content, held := corpus.Content(ref.file)
		// Server.Close is declared as Close.
		last := ref.name[strings.LastIndexByte(ref.name, '.')+1:]

		if held && !hasWord(string(content), last) {
			message := ref.file + " doesn't have " + ref.name + "."
			emit(fieldProblem(page, ref.key, ref.name, message))
		}
	}
}

func checkTests(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
	for _, ref := range testsIn("", page.Data) {
		// A subtest's name is written in no one form, so look for its test.
		test, _, _ := strings.Cut(ref.name, "/")
		content, _ := corpus.Content(ref.file)
		got := ref.file + "#" + ref.name

		switch {
		case !corpus.HasFile(ref.file):
			emit(fieldProblem(page, ref.key, got, "No test file at "+ref.file+"."))
		case !hasWord(string(content), test):
			emit(fieldProblem(page, ref.key, got, ref.file+" has no test "+test+"."))
		}
	}
}

// hasWord reports whether text has word with no letter, digit or underscore beside it.
func hasWord(text, word string) bool {
	for from := 0; word != ""; {
		found := strings.Index(text[from:], word)
		if found < 0 {
			break
		}

		start := from + found
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[start+len(word):])

		if !inWord(before) && !inWord(after) {
			return true
		}

		from = start + 1
	}

	return false
}

func inWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
