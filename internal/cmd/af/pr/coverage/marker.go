// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package coverage

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strings"
)

// marker starts a comment that leaves a function or a block out, and domain is
// the tree where no code may be left out.
const marker, domain = "//coverage:ignore", "internal/domain/"

// movedDomain matches the places that RFC 0018 gives the code of that tree, where
// no code may be left out either.
var movedDomain = regexp.MustCompile(`^internal/(platform/(bytesize|history|typeid)/|` +
	`modules/[^/]+/(internal/domain/|[^/]+\.go$))`)

var (
	errReason = errors.New("give the reason, as " + marker + " REASON")
	errDomain = errors.New(marker + " isn't allowed under " + domain +
		" or in its new places, so write a test")
	errTarget = errors.New("put " + marker + " on the line that opens a function or a block, " +
		"or right above it")
)

// span is the first and the last line that a marker leaves out.
type span struct{ first, last int }

// markers finds what the comments of one file leave out.
type markers struct {
	name  string
	files *token.FileSet
	code  lineSet
	opens map[int]span
	docs  map[*ast.CommentGroup]span
}

func (m *markers) line(position token.Pos) int { return m.files.Position(position).Line }

// read returns the line of a marker, its reason, and what it leaves out.
func (m *markers) read(group *ast.CommentGroup, comment *ast.Comment) (int, string, span, error) {
	number := m.line(comment.Pos())
	reason := strings.TrimSpace(strings.TrimPrefix(comment.Text, marker))

	target, found := m.docs[group]
	if !found {
		target, found = m.opens[number]
	}

	// A marker on a line of its own belongs to the line below its comment.
	if !found && !m.code[number] {
		target, found = m.opens[m.line(group.End())+1]
	}

	var err error

	switch {
	case strings.HasPrefix(m.name, domain), movedDomain.MatchString(m.name):
		err = errDomain
	case reason == "":
		err = errReason
	case !found:
		err = errTarget
	}

	if err != nil {
		err = fmt.Errorf("%s:%d: %w", m.name, number, err)
	}

	return number, reason, target, err
}

// isMarker tells a marker from a comment that only starts like one.
func isMarker(text string) bool {
	rest, found := strings.CutPrefix(text, marker)

	return found && (rest == "" || rest[0] == ' ' || rest[0] == '\t')
}

// ignored returns the lines that the markers of a file leave out, and reports
// each marker on an added line. Code holds the lines with code.
func (r *report) ignored(name string, files *token.FileSet, parsed *ast.File,
	code, added lineSet,
) (lineSet, error) {
	file := markers{name: name, files: files, code: code, opens: nil, docs: nil}
	file.opens, file.docs = targets(parsed, file.line)
	found := lineSet{}

	for _, group := range parsed.Comments {
		for _, comment := range group.List {
			if !isMarker(comment.Text) {
				continue
			}

			number, reason, target, err := file.read(group, comment)
			if err != nil {
				return nil, err
			}

			if added[number] {
				r.Details = append(r.Details, fmt.Sprintf("marker %s:%d: %s", name, number, reason))
			}

			for left := target.first; left <= target.last; left++ {
				found[left] = true
			}
		}
	}

	return found, nil
}

// targets maps the line that opens each function and block, and the doc comment
// of each function, to the lines that a marker there leaves out.
func targets(parsed *ast.File, line func(token.Pos) int) (
	map[int]span, map[*ast.CommentGroup]span,
) {
	opens, docs := map[int]span{}, map[*ast.CommentGroup]span{}

	// The walk meets the outer node first, so it keeps its line.
	add := func(open int, lines span) {
		if _, taken := opens[open]; !taken {
			opens[open] = lines
		}
	}
	// The lines that open and close a block stay, because the code around it
	// runs them too, unless the block is all on one line.
	inside := func(open, first, last int) {
		if first > last {
			first, last = open, open
		}

		add(open, span{first, last})
	}

	ast.Inspect(parsed, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncDecl:
			lines := span{line(node.Pos()), line(node.End())}
			add(lines.first, lines)

			if node.Doc != nil {
				docs[node.Doc] = lines
			}
		case *ast.BlockStmt:
			open := line(node.Lbrace)
			inside(open, open+1, line(node.Rbrace)-1)
		case *ast.CaseClause:
			inside(line(node.Pos()), line(node.Colon)+1, line(node.End()))
		case *ast.CommClause:
			inside(line(node.Pos()), line(node.Colon)+1, line(node.End()))
		}

		return true
	})

	return opens, docs
}
