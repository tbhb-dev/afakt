// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"runtime"
	"slices"
	"sync"

	kb "go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	kblint "go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint/rules"
)

var (
	errNoPages     = errors.New("no knowledge base pages or records")
	errMissingPage = errors.New("no knowledge base page")
)

// maxWorkers limits the goroutines. Each compiles the schemas, so more of them take longer.
const maxWorkers = 8

// loaded is the knowledge base of one view.
type loaded struct {
	corpus    *kb.Corpus
	rules     *kblint.Set
	relations []string           // The names that the schemas declare.
	failures  [][]kblint.Failure // What's wrong with the form of each page.
}

// openDisk opens the files on disk. With tree, those are all files below root,
// and otherwise the ones that Git doesn't ignore.
//
//nolint:ireturn // Sources gives only the interface.
func (r *Reader) openDisk(ctx context.Context, root, tree string) (View, error) {
	kind := kb.WorktreeView
	if tree != "" {
		kind = kb.DirectoryView
	}

	view, err := r.sources.Open(ctx, kb.ViewSpec{Root: root, Commit: "", Kind: kind})
	if err != nil {
		return nil, fmt.Errorf("open files on disk: %w", err)
	}

	return view, nil
}

// load reads every page and record of a view. It lists the files under a folder,
// or all of them without one. Pages can name any file of the repository, so
// whoever calls HasFile needs all of them. Without a page, it returns the files
// with errNoPages.
func (r *Reader) load(
	ctx context.Context, view View, folder string, needsSchema func(page string) bool,
) (loaded, error) {
	var none loaded

	names, err := view.List(ctx, folder)
	if err != nil {
		return none, fmt.Errorf("list the repository's files: %w", err)
	}

	set, err := kblint.NewSet(rules.All()...)
	if err != nil {
		return none, fmt.Errorf("initialize rules: %w", err)
	}

	result := loaded{corpus: new(kb.Corpus), rules: set, relations: nil, failures: nil}
	result.corpus.Files = names

	for _, name := range names {
		if page, ok := kb.SitePage(name); ok {
			result.corpus.SitePages = append(result.corpus.SitePages, page)
		}
	}

	names = slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return !kb.IsCandidate(name)
	})
	if len(names) == 0 {
		return result, errNoPages
	}

	files, unread := readPages(ctx, view, names)

	schemas, err := readSchemas(ctx, view)
	if err != nil {
		return none, err
	}

	// Parsing takes no context, so report an interruption during it here.
	err = r.parse(&result, names, files, schemas, needsSchema)

	err = errors.Join(err, ctx.Err())
	if err != nil {
		return none, err
	}

	for index, name := range names {
		if unread[name] != nil {
			result.corpus.Pages[index].Unreadable = unread[name].Error()
		}
	}

	return result, nil
}

// readPages reads all pages in one call, because each call for a commit starts
// Git. After an error it reads each one alone, so that a bad file can't hide the
// others.
func readPages(ctx context.Context, view View, names []string) (kb.Files, map[string]error) {
	files, err := view.Read(ctx, names)
	if err == nil {
		return files, nil
	}

	files.Data = make(map[string][]byte)
	unread := make(map[string]error)

	for _, name := range names {
		one, err := view.Read(ctx, []string{name})
		files.Data[name], unread[name] = one.Data[name], err
	}

	return files, unread
}

// parse adds the pages, and checks the ones that need it against the schemas.
// Its goroutines halve the time of a check on an idle machine.
func (r *Reader) parse(
	into *loaded, names []string, files, schemas kb.Files, needsSchema func(page string) bool,
) error {
	into.corpus.Pages = make([]*kb.Page, len(names))
	into.failures = make([][]kblint.Failure, len(names))
	workers := min(runtime.GOMAXPROCS(0), maxWorkers, len(names))
	errs := make([]error, workers)

	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			// Only one goroutine may use a parser or a schema.
			parser := r.parsers.NewParser()

			schema, err := r.schemas.Compile(schemas, into.rules)
			if err != nil {
				errs[worker] = fmt.Errorf("compile schemas: %w", err)

				return
			}

			if worker == 0 {
				into.relations = schema.Relations()
			}

			for index := worker; index < len(names); index += workers {
				page := parser.Parse(names[index], files.Data[names[index]])
				into.corpus.Pages[index] = page

				if page.Unreadable == "" {
					into.failures[index] = form(page, schema, needsSchema)
				}
			}
		})
	}

	group.Wait()

	// All of them compile the same files, so the first error says it all.
	return errors.Join(cmp.Or(errs...))
}

// form sets the kind of a page, and lists what's wrong with its form.
func form(page *kb.Page, schema Schema, needsSchema func(page string) bool) []kblint.Failure {
	page.Kind = schema.Kind(page)
	if !needsSchema(page.Path) {
		return nil
	}

	return schema.Check(page)
}

// readSchemas reads the schema files of a view: the CUE files directly in
// docs/cue, and the two that afakt shares with other repositories.
func readSchemas(ctx context.Context, view View) (kb.Files, error) {
	names, err := view.List(ctx, "docs/cue/")
	if err != nil {
		return kb.Files{}, fmt.Errorf("list schemas: %w", err)
	}

	names = slices.DeleteFunc(names, func(name string) bool {
		return path.Dir(name) != "docs/cue" || path.Ext(name) != ".cue"
	})

	files, err := view.Read(ctx, append(
		names, "rules/docs/schemas/docs.cue", "rules/docs/schemas/frontmatter.schema.json",
	))
	if err != nil {
		return kb.Files{}, fmt.Errorf("read schemas: %w", err)
	}

	return files, nil
}
