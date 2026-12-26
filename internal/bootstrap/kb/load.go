// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb assembles the knowledge base checker with repository readers.
package kb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
	"go.tbhb.dev/afakt/internal/adapter/outbound/kbmarkdown"
	"go.tbhb.dev/afakt/internal/app/kbcheck"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

var (
	errEmptyTree         = errors.New("no knowledge base pages or records in root")
	errMissingPage       = errors.New("no knowledge base page")
	errOutsideRepository = errors.New("path outside the repository")
)

// Load checks the current repository view.
// Selected paths may be absolute or relative to dir. With changed, the report covers
// all pages, but only the changed ones are checked against the schemas.
func Load(
	ctx context.Context, dir, tree string, staged bool, pages []string,
	changed func(page string) bool,
) (kblint.Report, *kb.Corpus, error) {
	root, err := sourceRoot(ctx, dir, tree)
	if err != nil {
		return kblint.Report{}, nil, fmt.Errorf("load repository: %w", err)
	}

	pages, err = relativePages(root, dir, pages, true)
	if err != nil {
		return kblint.Report{}, nil, err
	}

	loaded, err := loadView(ctx, loadCurrentRaw(ctx, root, tree, staged), false)
	if err != nil {
		return kblint.Report{}, nil, err
	}

	now := loaded.now

	err = validateSelection(ctx, root, tree, now, pages)
	if err != nil {
		return kblint.Report{}, nil, err
	}

	report, err := kbcheck.Run(loaded.schemas.set, kbcheck.Input{
		Now: now, Pages: pages, Changed: changed,
		Schema: func() (kbcheck.Schema, error) { return loaded.schemas.next() },
	})

	// Evaluating the rules takes no context, so report a cancellation during it here.
	return report, now, errors.Join(err, ctx.Err())
}

func sourceRoot(ctx context.Context, dir, tree string) (string, error) {
	if tree == "" {
		root, err := gitsnapshot.Root(ctx, dir)

		return root, errors.Join(err)
	}

	if !filepath.IsAbs(tree) {
		tree = filepath.Join(dir, tree)
	}

	absolute, err := filepath.Abs(tree)
	if err != nil {
		return "", fmt.Errorf("resolve root %q: %w", tree, err)
	}

	root, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("resolve root %q: %w", tree, err)
	}

	return root, nil
}

type rawCorpus struct {
	snapshot   *gitsnapshot.Snapshot
	sitePages  []string
	files      []string
	candidates []string
	data       map[string][]byte
	readErr    error
	err        error
}

type view struct {
	now     *kb.Corpus
	schemas *schemas
	texts   map[string][]kb.Piece
}

func loadView(ctx context.Context, nowRaw *rawCorpus, withTexts bool) (*view, error) {
	if nowRaw.err != nil {
		return nil, nowRaw.err
	}

	now, err := buildCorpus(ctx, nowRaw)
	if err != nil {
		return nil, err
	}

	compiled, err := loadSchemas(ctx, nowRaw.snapshot, now)
	if err != nil {
		return nil, err
	}

	loaded := &view{now: now, schemas: compiled, texts: nil}
	if withTexts {
		loaded.texts, err = readTexts(ctx, nowRaw.snapshot)
	}

	return loaded, err
}

func failedRaw(err error) *rawCorpus {
	raw := new(rawCorpus)
	raw.err = err

	return raw
}

func loadCurrentRaw(ctx context.Context, root, tree string, staged bool) *rawCorpus {
	open := gitsnapshot.OpenWorktree

	if tree != "" {
		open = gitsnapshot.OpenDir
	} else if staged {
		open = gitsnapshot.OpenIndex
	}

	snapshot, err := open(ctx, root)
	if err != nil {
		return failedRaw(fmt.Errorf("open current view: %w", err))
	}

	raw := readCorpus(ctx, snapshot)
	if tree != "" && raw.err == nil && len(raw.candidates) == 0 {
		raw.err = fmt.Errorf("%w: %q", errEmptyTree, root)
	}

	return raw
}

// Worktree queries resolve symlinks. Commit queries use only path spelling.
func relativePages(root, dir string, pages []string, symlinks ...bool) ([]string, error) {
	names := make([]string, 0, len(pages))
	for _, name := range pages {
		absolute := name
		if !filepath.IsAbs(name) {
			absolute = filepath.Join(dir, name)
		}

		absolute, err := filepath.Abs(absolute)
		if err != nil {
			return nil, fmt.Errorf("resolve page %q: %w", name, err)
		}

		if len(symlinks) > 0 && symlinks[0] {
			absolute, err = resolvePage(absolute)
		}

		if err != nil {
			return nil, fmt.Errorf("resolve page %q: %w", name, err)
		}

		relative, err := filepath.Rel(root, absolute)
		if err != nil || relative == ".." ||
			strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("%w: %q", errOutsideRepository, name)
		}

		names = append(names, filepath.ToSlash(relative))
	}

	return names, nil
}

// Resolve existing ancestors even when the named page was deleted.
func resolvePage(name string) (string, error) {
	resolved, err := filepath.EvalSymlinks(name)
	if !errors.Is(err, os.ErrNotExist) || filepath.Dir(name) == name {
		return resolved, errors.Join(err)
	}

	parent, err := resolvePage(filepath.Dir(name))
	if err != nil {
		return "", err
	}

	return filepath.Join(parent, filepath.Base(name)), nil
}

func validateSelection(
	ctx context.Context, root, tree string, now *kb.Corpus, names []string,
) error {
	var ancestor *gitsnapshot.Snapshot

	for _, name := range names {
		if now.At(name) != nil {
			continue
		}

		if tree != "" || !candidate(name) {
			return fmt.Errorf("%w: %q", errMissingPage, name)
		}

		// A deleted page can still be the target of findings from surviving pages.
		// Git only needs to tell us whether that path existed.
		if ancestor == nil {
			var err error

			ancestor, err = openAncestor(ctx, root)
			if err != nil {
				return fmt.Errorf("look up %q in ancestor: %w", name, err)
			}
		}

		exists, err := ancestor.Has(ctx, name)
		if err != nil {
			return fmt.Errorf("look up %q: %w", name, err)
		}

		if !exists {
			return fmt.Errorf("%w: %q", errMissingPage, name)
		}
	}

	return nil
}

func openAncestor(ctx context.Context, root string) (*gitsnapshot.Snapshot, error) {
	merge, err := gitsnapshot.MergeBase(ctx, root, "origin/main")
	if err != nil {
		return nil, fmt.Errorf("resolve ancestor: %w", err)
	}

	ancestor, err := gitsnapshot.OpenCommit(ctx, root, merge)

	return ancestor, errors.Join(err)
}

func candidate(name string) bool {
	if kb.IsRecord(name) {
		return true
	}

	if strings.HasPrefix(path.Base(name), "_") {
		return false
	}

	switch path.Ext(name) {
	case ".md", ".mdx":
		return strings.HasPrefix(name, "docs/src/content/docs/")
	}

	return false
}

func readCorpus(ctx context.Context, snapshot *gitsnapshot.Snapshot) *rawCorpus {
	names, err := snapshot.List(ctx, "")
	if err != nil {
		return failedRaw(fmt.Errorf("list the repository's files: %w", err))
	}

	raw := new(rawCorpus)
	raw.snapshot, raw.files = snapshot, names

	for _, name := range names {
		if strings.HasPrefix(name, "docs/src/pages/") && path.Ext(name) == ".astro" {
			raw.sitePages = append(raw.sitePages, strings.TrimPrefix(name, "docs/src/pages/"))
		}

		if candidate(name) {
			raw.candidates = append(raw.candidates, name)
		}
	}

	raw.data, raw.readErr = snapshot.ReadAll(ctx, raw.candidates)

	return raw
}

func buildCorpus(
	ctx context.Context,
	raw *rawCorpus,
) (*kb.Corpus, error) {
	pages := make([]*kb.Page, len(raw.candidates))

	if raw.readErr != nil {
		parser := kbmarkdown.NewParser()

		for index, name := range raw.candidates {
			if ctx.Err() != nil {
				break
			}

			// Retry individual pages so an unreadable file cannot hide its peers.
			item, err := raw.snapshot.ReadAll(ctx, []string{name})
			pages[index] = readPage(parser, name, item[name], err)
		}
	} else {
		parseParallel(ctx, raw.candidates, raw.data, pages)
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

func parseParallel(
	ctx context.Context,
	candidates []string,
	data map[string][]byte,
	pages []*kb.Page,
) {
	workers := min(runtime.GOMAXPROCS(0), maxWorkers, len(candidates))
	if workers == 0 {
		return
	}

	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			parser := kbmarkdown.NewParser()

			for index := worker; index < len(candidates); index += workers {
				if ctx.Err() != nil {
					return
				}

				name := candidates[index]
				pages[index] = readPage(parser, name, data[name], nil)
			}
		})
	}

	group.Wait()
}

func readPage(
	parser *kbmarkdown.Parser,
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
