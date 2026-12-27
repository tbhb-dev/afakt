// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

var (
	errEmptyTree   = errors.New("no knowledge base pages or records in root")
	errMissingPage = errors.New("no knowledge base page")
)

// Load checks the current repository view.
// Selected paths may be absolute or relative to dir. With changed, the report covers
// all pages, but only the changed ones are checked against the schemas.
func (r *Reader) Load(
	ctx context.Context, dir, tree string, pages []string, changed func(page string) bool,
) (kblint.Report, *kb.Corpus, error) {
	root, err := r.sources.Root(ctx, dir, tree)
	if err != nil {
		return kblint.Report{}, nil, fmt.Errorf("load repository: %w", err)
	}

	pages, err = r.sources.Relative(ctx, kb.Paths{
		Root: root, Dir: dir, Names: pages, ResolveLinks: true,
	})
	if err != nil {
		return kblint.Report{}, nil, errors.Join(err)
	}

	loaded, err := r.loadView(ctx, r.loadCurrentRaw(ctx, root, tree, ""), false)
	if err != nil {
		return kblint.Report{}, nil, err
	}

	now := loaded.now

	err = r.validateSelection(ctx, root, tree, now, pages)
	if err != nil {
		return kblint.Report{}, nil, err
	}

	report, err := check(loaded.schemas.set, checkInput{
		now: now, pages: pages, changed: changed, schema: loaded.schemas.next,
	})

	// Evaluating the rules takes no context, so report a cancellation during it here.
	return report, now, errors.Join(err, ctx.Err())
}

type rawCorpus struct {
	view       View
	sitePages  []string
	files      []string
	candidates []string
	data       kb.Files
	readErr    error
	err        error
}

type loadedView struct {
	now     *kb.Corpus
	schemas *schemas
	texts   map[string][]kb.Piece
}

func (r *Reader) loadView(
	ctx context.Context, nowRaw *rawCorpus, withTexts bool,
) (*loadedView, error) {
	if nowRaw.err != nil {
		return nil, nowRaw.err
	}

	now, err := r.buildCorpus(ctx, nowRaw)
	if err != nil {
		return nil, err
	}

	compiled, err := r.loadSchemas(ctx, nowRaw.view, now)
	if err != nil {
		return nil, err
	}

	loaded := &loadedView{now: now, schemas: compiled, texts: nil}
	if withTexts {
		loaded.texts, err = readTexts(ctx, nowRaw.view)
	}

	return loaded, err
}

func failedRaw(err error) *rawCorpus {
	raw := new(rawCorpus)
	raw.err = err

	return raw
}

func (r *Reader) loadCurrentRaw(ctx context.Context, root, tree, folder string) *rawCorpus {
	kind := kb.WorktreeView

	if tree != "" {
		kind = kb.DirectoryView
	}

	view, err := r.sources.Open(ctx, kb.ViewSpec{Root: root, Commit: "", Kind: kind})
	if err != nil {
		return failedRaw(fmt.Errorf("open current view: %w", err))
	}

	raw := readCorpus(ctx, view, folder)
	if tree != "" && raw.err == nil && len(raw.candidates) == 0 {
		raw.err = fmt.Errorf("%w: %q", errEmptyTree, root)
	}

	return raw
}

func (r *Reader) validateSelection(
	ctx context.Context, root, tree string, now *kb.Corpus, names []string,
) error {
	past := ancestor{sources: r.sources, root: root, view: nil}

	for _, name := range names {
		if now.At(name) != nil {
			continue
		}

		if tree != "" || !kb.IsCandidate(name) {
			return fmt.Errorf("%w: %q", errMissingPage, name)
		}

		// A deleted page can still be the target of findings from surviving pages.
		// Git only needs to tell us whether that path existed.
		exists, err := past.has(ctx, name)
		if err != nil {
			return err
		}

		if !exists {
			return fmt.Errorf("%w: %q", errMissingPage, name)
		}
	}

	return nil
}

// ancestor is the commit where the branch split from origin/main. Its view opens
// with the first question.
type ancestor struct {
	sources Sources
	root    string
	view    View
}

func (a *ancestor) has(ctx context.Context, name string) (bool, error) {
	if a.view == nil {
		err := a.open(ctx)
		if err != nil {
			return false, fmt.Errorf("look up %q in ancestor: %w", name, err)
		}
	}

	exists, err := a.view.Has(ctx, name)
	if err != nil {
		return false, fmt.Errorf("look up %q: %w", name, err)
	}

	return exists, nil
}

func (a *ancestor) open(ctx context.Context) error {
	merge, err := a.sources.MergeBase(ctx, a.root, "origin/main")
	if err != nil {
		return fmt.Errorf("resolve ancestor: %w", err)
	}

	a.view, err = a.sources.Open(ctx, kb.ViewSpec{
		Root: a.root, Commit: merge, Kind: kb.CommitView,
	})

	return errors.Join(err)
}

// readCorpus lists the files under a folder, or all of them without one. Pages can
// name any file of the repository, so whoever calls HasFile needs all of them.
func readCorpus(ctx context.Context, view View, folder string) *rawCorpus {
	names, err := view.List(ctx, folder)
	if err != nil {
		return failedRaw(fmt.Errorf("list the repository's files: %w", err))
	}

	raw := new(rawCorpus)
	raw.view, raw.files = view, names

	for _, name := range names {
		if page, ok := kb.SitePage(name); ok {
			raw.sitePages = append(raw.sitePages, page)
		}

		if kb.IsCandidate(name) {
			raw.candidates = append(raw.candidates, name)
		}
	}

	raw.data, raw.readErr = view.Read(ctx, raw.candidates)

	return raw
}

func (r *Reader) buildCorpus(ctx context.Context, raw *rawCorpus) (*kb.Corpus, error) {
	pages := make([]*kb.Page, len(raw.candidates))

	if raw.readErr != nil {
		parser := r.parsers.NewParser()

		for index, name := range raw.candidates {
			if ctx.Err() != nil {
				break
			}

			// Retry individual pages so an unreadable file cannot hide its peers.
			item, err := raw.view.Read(ctx, []string{name})
			pages[index] = readPage(parser, name, item.Data[name], err)
		}
	} else {
		r.parseParallel(ctx, raw.candidates, raw.data, pages)
	}

	result := new(kb.Corpus)
	result.Pages = pages
	result.SitePages = raw.sitePages
	result.Files = raw.files

	return result, errors.Join(ctx.Err())
}

const (
	maxPageSize = 1 << 20
	maxWorkers  = 8
)

func (r *Reader) parseParallel(
	ctx context.Context, candidates []string, files kb.Files, pages []*kb.Page,
) {
	workers := min(runtime.GOMAXPROCS(0), maxWorkers, len(candidates))
	if workers == 0 {
		return
	}

	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			parser := r.parsers.NewParser()

			for index := worker; index < len(candidates); index += workers {
				if ctx.Err() != nil {
					return
				}

				name := candidates[index]
				pages[index] = readPage(parser, name, files.Data[name], nil)
			}
		})
	}

	group.Wait()
}

func readPage(
	parser Parser,
	name string,
	data []byte,
	err error,
) *kb.Page {
	switch {
	case err != nil:
		return unreadablePage(name, err.Error())
	case data == nil:
		return unreadablePage(name, "Page contents unavailable.")
	case len(data) == 0:
		return unreadablePage(name, "Page is empty.")
	case len(data) > maxPageSize:
		return unreadablePage(name, "Page exceeds 1 MiB.")
	default:
		return parser.Parse(name, data)
	}
}

func unreadablePage(name, message string) *kb.Page {
	page := new(kb.Page)
	page.Path, page.Unreadable = name, message

	return page
}
