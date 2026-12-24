// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	excerptLimit = 200
	reportLimit  = 8000
)

type position struct {
	Line   int `json:"line,omitempty"`
	Column int `json:"column,omitempty"`
}

type place struct {
	position

	Page string    `json:"page"`
	End  *position `json:"end,omitempty"`
}

type related struct {
	place

	Note string `json:"note"`
}

//nolint:tagliatelle // The CLI schema requires snake_case fields.
type finding struct {
	place

	Rule    kblint.Name  `json:"rule"`
	Level   kblint.Level `json:"level"`
	Key     string       `json:"key"`
	Message string       `json:"message"`
	Fix     string       `json:"fix"`
	Value   string       `json:"value"`
	Allowed []string     `json:"allowed_values"`
	Related []related    `json:"related"`
}

//nolint:tagliatelle // The CLI schema requires snake_case fields.
type summary struct {
	SchemaVersion string         `json:"schema_version"`
	PagesChecked  int            `json:"pages_checked"`
	Errors        int            `json:"errors"`
	Advice        int            `json:"advice"`
	Shown         int            `json:"findings_shown"`
	Total         int            `json:"findings_total"`
	Hint          string         `json:"hint,omitempty"`
	Skipped       []kblint.Scope `json:"skipped_scopes"`
	Findings      []finding      `json:"findings"`
	pages         int
}

func excerpt(value string) string {
	var out strings.Builder

	count := 0
	for _, char := range value {
		if count == excerptLimit {
			break
		}

		if unicode.IsControl(char) || unicode.IsSpace(char) || unicode.Is(unicode.Cf, char) {
			char = ' '
		}

		out.WriteRune(char)

		count++
	}

	return out.String()
}

func locate(path string, span kb.Span, now, base *kb.Corpus) place {
	result := place{Page: excerpt(path), Line: 0, Column: 0, End: nil}

	page := now.At(path)
	if page == nil && base != nil {
		page = base.At(path)
	}

	if page != nil && span.End > 0 && span.Start >= 0 &&
		span.End >= span.Start && span.End <= len(page.Source) {
		result.position = coordinates(page.Source[:span.Start])
		end := coordinates(page.Source[:span.End])
		result.End = &end
	}

	return result
}

func coordinates(prefix []byte) position {
	return position{
		Line:   bytes.Count(prefix, []byte{'\n'}) + 1,
		Column: utf8.RuneCount(prefix[bytes.LastIndexByte(prefix, '\n')+1:]) + 1,
	}
}

func describe(item kblint.Finding, now, base *kb.Corpus, rules *kblint.Set) finding {
	rule, _ := rules.Get(item.Rule)

	got := finding{
		place: locate(item.Page, item.At, now, base),
		Rule:  item.Rule, Level: item.Level, Key: excerpt(item.Key),
		Message: excerpt(item.Message), Fix: rule.Fix, Value: excerpt(item.Got),
		Allowed: []string{}, Related: []related{},
	}

	if item.Rule == "page.unreadable" {
		if got.Line == 0 {
			got.position = position{Line: 1, Column: 1}
		}

		got.Message = strings.TrimRight(strings.TrimSpace(got.Message), ".") + "."
	}

	for _, value := range item.Allowed {
		got.Allowed = append(got.Allowed, excerpt(value))
	}

	if len(got.Allowed) > 0 {
		got.Fix = "Use one of: " + strings.Join(got.Allowed, ", ") + "."
	}

	for _, r := range item.Related {
		location := locate(r.Page, r.At, now, base)
		got.Related = append(got.Related, related{place: location, Note: excerpt(r.Note)})
	}

	return got
}

func summarize(report kblint.Report, now, base *kb.Corpus, rules *kblint.Set) summary {
	result := summary{
		SchemaVersion: "v1", PagesChecked: report.Pages,
		Skipped:  append([]kblint.Scope{}, report.Skipped...),
		Findings: make([]finding, 0, len(report.Findings)),
		Errors:   0, Advice: 0, Shown: len(report.Findings),
		Total: len(report.Findings), Hint: "", pages: 0,
	}

	pages := make(map[string]bool)
	for _, item := range report.Findings {
		pages[item.Page] = true
		if item.Level == kblint.Error {
			result.Errors++
		} else {
			result.Advice++
		}

		result.Findings = append(result.Findings, describe(item, now, base, rules))
	}

	result.pages = len(pages)

	return result
}

//nolint:wrapcheck // The command wraps write errors.
func (s summary) write(out io.Writer, format string, all bool) error {
	data, err := s.encode(format)
	if err != nil {
		return err
	}

	if !all && len(data) > reportLimit {
		s.Hint = "Use --all to show every finding."
		findings := s.Findings
		shown := sort.Search(len(findings), func(index int) bool {
			s.Findings, s.Shown = findings[:index+1], index+1
			data, err = s.encode(format)

			return err != nil || len(data) > reportLimit
		})

		if err != nil {
			return err
		}

		s.Findings, s.Shown = findings[:shown], shown

		data, err = s.encode(format)
		if err != nil {
			return err
		}
	}

	_, err = out.Write(data)

	return err
}

func (s summary) encode(format string) ([]byte, error) {
	if format == cmdutil.ModeJSON {
		var out bytes.Buffer

		err := json.NewEncoder(&out).Encode(s)

		return out.Bytes(), err
	}

	return s.text(), nil
}

func plural(count int, word string) string {
	if count == 1 {
		return word
	}

	return word + "s"
}

func (s summary) text() []byte {
	var out bytes.Buffer

	fmt.Fprintf(&out, "%d %s and %d advice on %d %s. Checked %d %s.",
		s.Errors, plural(s.Errors, "error"), s.Advice, s.pages, plural(s.pages, "page"),
		s.PagesChecked, plural(s.PagesChecked, "page"))

	if s.Hint != "" {
		fmt.Fprintf(&out, " Showing %d of %d findings. %s", s.Shown, s.Total, s.Hint)
	}

	for _, scope := range s.Skipped {
		fmt.Fprintf(&out, " Skipped %s checks.", scope)
	}

	out.WriteByte('\n')

	var previous string
	for _, item := range s.Findings {
		if item.Page != previous {
			fmt.Fprintln(&out, item.Page)
			previous = item.Page
		}

		out.WriteString("  ")

		if item.Line != 0 {
			fmt.Fprintf(&out, "%d:%d ", item.Line, item.Column)
		}

		fmt.Fprintf(&out, "%s %s: %s %s\n", item.Level, item.Rule, item.Message, item.Fix)
	}

	return out.Bytes()
}
