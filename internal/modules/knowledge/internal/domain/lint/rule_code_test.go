// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lint_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

const (
	nameMissing = "name.missing"
	testMissing = "test.missing"
	codeKey     = "x-afakt-code"
)

// held has one page, and the contents of the files that it names.
func held(page *domain.Page, files map[string]string) *domain.Corpus {
	corpus := &domain.Corpus{
		Pages: []*domain.Page{page}, SitePages: nil, Files: slices.Sorted(maps.Keys(files)),
	}
	contents := make(map[string][]byte)

	for _, name := range lint.NamedFiles(corpus) {
		contents[name] = []byte(files[name])
	}

	corpus.Hold(domain.Files{Data: contents})

	return corpus
}

func reported(t *testing.T, rule lint.Name, data map[string]any, files map[string]string) []string {
	t.Helper()

	page := new(domain.Page)
	page.Data = data

	var found []string

	for _, problem := range corpusProblems(t, rule, page, held(page, files)) {
		found = append(found, problem.Key+" "+problem.Got+": "+problem.Message)
	}

	return found
}

func TestMissingName(t *testing.T) {
	t.Parallel()

	const file = "a.go"

	files := map[string]string{
		file: "func (s *Server) Close() {}\nfunc recordExit_old() {}\nStop2", "folder/b.go": "",
	}
	data := map[string]any{codeKey: []any{
		map[string]any{"file": file, "names": []any{
			"Close", "Server.Close", "recordExit_old", "Server.Shut", "recordExit", "Stop", 7,
		}},
		map[string]any{"file": "gone.go", "names": []any{"keepExit"}}, // path.missing's.
		map[string]any{"file": file},
		"not an entry",
		map[string]any{"file": "folder/", "names": []any{"unread"}},
	}}

	want := []string{
		"x-afakt-code[0].names[3] Server.Shut: a.go doesn't have Server.Shut.",
		"x-afakt-code[0].names[4] recordExit: a.go doesn't have recordExit.",
		"x-afakt-code[0].names[5] Stop: a.go doesn't have Stop.",
	}
	if got := reported(t, nameMissing, data, files); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// A name counts only as a whole word, whatever stands around it.
func TestMissingNameWholeWord(t *testing.T) {
	t.Parallel()

	part := func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }

	rapid.Check(t, func(run *rapid.T) {
		name := rapid.StringMatching(`[ab_1]{0,3}`).Draw(run, "name")
		text := rapid.StringMatching(`[ab_1 .(é-]{0,12}`).Draw(run, "text")
		data := map[string]any{codeKey: []any{
			map[string]any{"file": "a.py", "names": []any{name}},
		}}

		got := reported(t, nameMissing, data, map[string]string{"a.py": text})
		if want := slices.Contains(strings.FieldsFunc(text, part), name); want != (got == nil) {
			run.Fatalf("%q in %q: got %q, want it found: %t", name, text, got, want)
		}
	})
}

func TestMissingTest(t *testing.T) {
	t.Parallel()

	const file = "a_test.go"

	files := map[string]string{file: "func TestA(t) {}\nfunc TestAgyProxy(t) {}\n"}
	test := func(name string) map[string]any { return map[string]any{"test": name} }
	data := map[string]any{
		"x-afakt-tests": []any{
			test(file + "#TestA"), test(file + "#TestA/some part"), test(file + "#TestAgy"),
			test("gone_test.go#TestA"), test("no name"), map[string]any{"test": 7},
		},
		"x-afakt-requirements": []any{map[string]any{
			"evidence": []any{test(file + "#TestB/TestA")},
		}},
		"other": "a.md#heading",
	}

	want := []string{
		"x-afakt-requirements[0].evidence[0].test a_test.go#TestB/TestA: a_test.go has no test TestB.",
		"x-afakt-tests[2].test a_test.go#TestAgy: a_test.go has no test TestAgy.",
		"x-afakt-tests[3].test gone_test.go#TestA: No test file at gone_test.go.",
	}
	if got := reported(t, testMissing, data, files); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
