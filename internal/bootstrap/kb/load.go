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
	"strings"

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
	errOutsideRepository = errors.New("page outside the repository")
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

	snapshot, now, err := currentCorpus(ctx, root, tree, staged)
	if err != nil {
		return kblint.Report{}, nil, nil, err
	}

	var before *kb.Corpus
	if tree == "" && base != "" {
		before, err = baseCorpus(ctx, root, base)
		if err != nil {
			return kblint.Report{}, nil, nil, err
		}
	}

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
			ok, _ := snapshot.Has(ctx, name)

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

func currentCorpus(
	ctx context.Context,
	root, tree string,
	staged bool,
) (*gitsnapshot.Snapshot, *kb.Corpus, error) {
	open := gitsnapshot.OpenWorktree

	if tree != "" {
		open = gitsnapshot.OpenDir
	} else if staged {
		open = gitsnapshot.OpenIndex
	}

	snapshot, err := open(ctx, root)
	if err != nil {
		return nil, nil, fmt.Errorf("open current view: %w", err)
	}

	now, err := corpus(ctx, snapshot)
	if err != nil {
		return nil, nil, err
	}

	if tree != "" && len(now.Pages) == 0 {
		return nil, nil, fmt.Errorf("%w: %q", errEmptyTree, root)
	}

	return snapshot, now, nil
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

func baseCorpus(ctx context.Context, root, base string) (*kb.Corpus, error) {
	merge, err := gitsnapshot.MergeBase(ctx, root, base)
	if err != nil {
		return nil, fmt.Errorf("resolve base: %w", err)
	}

	snapshot, err := gitsnapshot.OpenCommit(ctx, root, merge)
	if err != nil {
		return nil, fmt.Errorf("open base: %w", err)
	}

	return corpus(ctx, snapshot)
}

type emptySchema struct{}

func (emptySchema) Check(*kb.Page) []kbcheck.Failure { return nil }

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

func corpus(ctx context.Context, snapshot *gitsnapshot.Snapshot) (*kb.Corpus, error) {
	names, err := snapshot.List(ctx, "docs/src/")
	if err != nil {
		return nil, fmt.Errorf("list knowledge base files: %w", err)
	}

	result := new(kb.Corpus)

	var candidates []string

	for _, name := range names {
		if strings.HasPrefix(name, "docs/src/pages/") && path.Ext(name) == ".astro" {
			result.SitePages = append(result.SitePages, strings.TrimPrefix(name, "docs/src/pages/"))
		}

		if candidate(name) {
			candidates = append(candidates, name)
		}
	}

	data, readErr := snapshot.ReadAll(ctx, candidates)
	for _, name := range candidates {
		if readErr != nil {
			// Retry individual pages so an unreadable file cannot hide its peers.
			data, err = snapshot.ReadAll(ctx, []string{name})
		}

		result.Pages = append(result.Pages, readPage(name, data[name], err))
	}

	return result, errors.Join(ctx.Err())
}

const maxPageSize = 1 << 20

func readPage(name string, data []byte, err error) *kb.Page {
	page := new(kb.Page)
	page.Path = name

	switch {
	case err != nil:
		page.Unreadable = err.Error()
	case data == nil:
		page.Unreadable = "Page contents unavailable."
	case len(data) == 0:
		page.Unreadable = "Page is empty."
	case len(data) > maxPageSize:
		page.Unreadable = "Page exceeds 1 MiB."
	default:
		page = kbmarkdown.Parse(name, data)
	}

	return page
}
