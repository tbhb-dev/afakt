// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb assembles the knowledge base checker with repository readers.
package kb

import (
	"bytes"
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
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

var (
	errEmptyTree         = errors.New("no knowledge base pages or records in root")
	errMissingPage       = errors.New("no knowledge base page in either view")
	errOutsideRepository = errors.New("path outside the repository")
)

// Load checks the current repository view against the merge base, if supplied.
// Selected paths may be absolute or relative to dir.
func Load(ctx context.Context, dir, tree, base string, staged bool, pages []string) (
	kblint.Report, *kb.Corpus, *kb.Corpus, error,
) {
	root, err := sourceRoot(ctx, dir, tree)
	if err != nil {
		return kblint.Report{}, nil, nil, fmt.Errorf("load repository: %w", err)
	}

	pages, err = relativePages(root, dir, pages)
	if err != nil {
		return kblint.Report{}, nil, nil, err
	}

	loaded, err := loadViews(ctx, root, tree, base, staged)
	if err != nil {
		return kblint.Report{}, nil, nil, err
	}

	now, before := loaded.now, loaded.before

	err = validateSelection(now, before, pages)
	if err != nil {
		return kblint.Report{}, nil, nil, err
	}

	set, err := kblint.NewSet(rules.All()...)
	if err != nil {
		return kblint.Report{}, nil, nil, fmt.Errorf("initialize rules: %w", err)
	}

	report, err := kbcheck.Run(set, kbcheck.Input{
		Now: now, Base: before, Pages: pages,
		Files: files(func(name string) bool {
			ok, _ := loaded.snapshot.Has(ctx, name)

			return ok
		}),
		Schema: func() (kbcheck.Schema, error) { return emptySchema{}, nil },
	})

	// Evaluating the rules takes no context, so report a cancellation during it here.
	return report, now, before, errors.Join(err, ctx.Err())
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
	candidates []string
	data       map[string][]byte
	readErr    error
	err        error
}

// views has the current view, and the base view if there is one.
type views struct {
	snapshot    *gitsnapshot.Snapshot // The current view's files.
	now, before *kb.Corpus
}

func loadViews(ctx context.Context, root, tree, base string, staged bool) (*views, error) {
	var baseRaw *rawCorpus

	baseCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	if tree == "" && base != "" {
		go func() {
			defer close(done)

			baseRaw = loadBaseRaw(baseCtx, root, base)
		}()
	} else {
		close(done)
	}

	defer func() {
		cancel()
		<-done
	}()

	nowRaw := loadCurrentRaw(ctx, root, tree, staged)
	if nowRaw.err != nil {
		return nil, nowRaw.err
	}

	now, err := buildCorpus(ctx, nowRaw, nil)
	if err != nil {
		return nil, err
	}

	if tree != "" && len(now.Pages) == 0 {
		return nil, fmt.Errorf("%w: %q", errEmptyTree, root)
	}

	err = loadKinds(ctx, nowRaw.snapshot, now)
	if err != nil {
		return nil, err
	}

	<-done

	var before *kb.Corpus
	if baseRaw != nil {
		before, err = finishBase(ctx, baseRaw, now)
		if err != nil {
			return nil, err
		}
	}

	return &views{snapshot: nowRaw.snapshot, now: now, before: before}, nil
}

func finishBase(ctx context.Context, baseRaw *rawCorpus, now *kb.Corpus) (*kb.Corpus, error) {
	if baseRaw.err != nil {
		return nil, baseRaw.err
	}

	reuse := make(map[string]*kb.Page, len(now.Pages))
	for _, page := range now.Pages {
		reuse[page.Path] = page
	}

	before, err := buildCorpus(ctx, baseRaw, reuse)
	if err != nil {
		return nil, err
	}

	// Nobody can repair a commit, so its pages have no kind if its schemas are unusable.
	_ = loadKinds(ctx, baseRaw.snapshot, before)

	return before, errors.Join(ctx.Err())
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

	return readCorpus(ctx, snapshot)
}

func loadBaseRaw(ctx context.Context, root, base string) *rawCorpus {
	merge, err := gitsnapshot.MergeBase(ctx, root, base)
	if err != nil {
		return failedRaw(fmt.Errorf("resolve base: %w", err))
	}

	snapshot, err := gitsnapshot.OpenCommit(ctx, root, merge)
	if err != nil {
		return failedRaw(fmt.Errorf("open base: %w", err))
	}

	return readCorpus(ctx, snapshot)
}

func relativePages(root, dir string, pages []string) ([]string, error) {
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

		absolute, err = resolvePage(absolute)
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

// Resolve existing ancestors even when a page was deleted since the base.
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

func validateSelection(now, before *kb.Corpus, names []string) error {
	for _, name := range names {
		if now.At(name) == nil && (before == nil || before.At(name) == nil) {
			return fmt.Errorf("%w: %q", errMissingPage, name)
		}
	}

	return nil
}

type emptySchema struct{}

func (emptySchema) Check(*kb.Page) []kblint.Failure { return nil }

type files func(string) bool

func (f files) Has(name string) bool { return f(name) }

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
	names, err := snapshot.List(ctx, "docs/src/")
	if err != nil {
		return failedRaw(fmt.Errorf("list knowledge base files: %w", err))
	}

	raw := new(rawCorpus)
	raw.snapshot = snapshot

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
	reuse map[string]*kb.Page,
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
			pages[index] = readPage(parser, name, item[name], err, reuse[name])
		}
	} else {
		parseParallel(ctx, raw.candidates, raw.data, pages, reuse)
	}

	result := new(kb.Corpus)
	result.Pages = pages
	result.SitePages = raw.sitePages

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
	reuse map[string]*kb.Page,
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
				pages[index] = readPage(parser, name, data[name], nil, reuse[name])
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
	prev *kb.Page,
) *kb.Page {
	switch {
	case err == nil && prev != nil && prev.Source != nil && bytes.Equal(data, prev.Source):
		page := *prev
		page.Kind = kb.Kind{StatusKey: ""} // Each view has its own schemas.

		return &page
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
