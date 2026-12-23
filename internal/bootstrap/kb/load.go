// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb assembles the knowledge base checker with repository readers.
package kb

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
	"go.tbhb.dev/afakt/internal/adapter/outbound/kbmarkdown"
	"go.tbhb.dev/afakt/internal/app/kbcheck"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

var errMissingPage = errors.New("no knowledge base page in either view")

// Load checks the current repository view against the merge base, if supplied.
func Load(ctx context.Context, dir, base string, staged bool, pages []string) (
	kblint.Report, *kb.Corpus, *kb.Corpus, error,
) {
	root, err := gitsnapshot.Root(ctx, dir)
	if err != nil {
		return kblint.Report{}, nil, nil, err
	}

	open := gitsnapshot.OpenWorktree
	if staged {
		open = gitsnapshot.OpenIndex
	}

	snapshot, err := open(ctx, root)
	if err != nil {
		return kblint.Report{}, nil, nil, err
	}

	now, err := corpus(ctx, snapshot)
	if err != nil {
		return kblint.Report{}, nil, nil, err
	}

	var before *kb.Corpus
	if base != "" {
		before, err = baseCorpus(ctx, root, base)
		if err != nil {
			return kblint.Report{}, nil, nil, err
		}
	}

	for _, name := range pages {
		if now.At(name) == nil && (before == nil || before.At(name) == nil) {
			return kblint.Report{}, nil, nil, fmt.Errorf("%w: %q", errMissingPage, name)
		}
	}

	set, err := kblint.NewSet(rules.All()...)
	if err != nil {
		return kblint.Report{}, nil, nil, err
	}

	report, err := kbcheck.Run(set, kbcheck.Input{
		Now: now, Base: before, Pages: pages, Files: files{ctx, snapshot},
		Schema: func() (kbcheck.Schema, error) { return emptySchema{}, nil },
	})

	return report, now, before, err
}

func baseCorpus(ctx context.Context, root, base string) (*kb.Corpus, error) {
	merge, err := gitsnapshot.MergeBase(ctx, root, base)
	if err != nil {
		return nil, err
	}

	snapshot, err := gitsnapshot.OpenCommit(ctx, root, merge)
	if err != nil {
		return nil, err
	}

	return corpus(ctx, snapshot)
}

type emptySchema struct{}

func (emptySchema) Check(*kb.Page) []kbcheck.Failure { return nil }

type files struct {
	ctx      context.Context
	snapshot *gitsnapshot.Snapshot
}

func (f files) Has(name string) bool {
	ok, _ := f.snapshot.Has(f.ctx, name)

	return ok
}

func candidate(name string) bool {
	if strings.HasPrefix(path.Base(name), "_") {
		return false
	}

	switch path.Ext(name) {
	case ".md", ".mdx":
		return strings.HasPrefix(name, "docs/src/content/docs/")
	case ".yaml":
		relative, within := strings.CutPrefix(name, "docs/src/")
		folder, file, ok := strings.Cut(relative, "/")

		return within && ok && folder != "" && !strings.Contains(file, "/")
	default:
		return false
	}
}

func corpus(ctx context.Context, snapshot *gitsnapshot.Snapshot) (*kb.Corpus, error) {
	names, err := snapshot.List(ctx, "docs/src/")
	if err != nil {
		return nil, err
	}

	result := new(kb.Corpus)
	var candidates []string
	for _, name := range names {
		if candidate(name) {
			candidates = append(candidates, name)
		}

		if route, ok := siteRoute(name); ok {
			result.Routes = append(result.Routes, route)
		}
	}

	data, readErr := snapshot.ReadAll(ctx, candidates)
	for _, name := range candidates {
		if readErr != nil {
			// Retry individual pages so an unreadable file cannot hide its peers.
			data, err = snapshot.ReadAll(ctx, []string{name})
		}

		if page := readPage(name, data[name], err); page != nil {
			result.Pages = append(result.Pages, page)
		}
	}

	return result, ctx.Err()
}

func siteRoute(name string) (string, bool) {
	route, ok := strings.CutPrefix(name, "docs/src/pages/")
	if !ok || path.Ext(route) != ".astro" {
		return "", false
	}

	route = strings.TrimSuffix(route, ".astro")
	switch {
	case strings.Contains(path.Base(route), "["):
		return strings.TrimSuffix(route, path.Base(route)) + "*", true
	case route == "index":
		return "", true
	default:
		return strings.TrimSuffix(route, "/index"), true
	}
}

const maxPageSize = 1 << 20

func readPage(name string, data []byte, err error) *kb.Page {
	page := new(kb.Page)
	page.Path = name
	switch {
	case err != nil:
		page.Unreadable = err.Error()
	case len(data) > maxPageSize:
		page.Unreadable = "Page exceeds 1 MiB."
	default:
		page = kbmarkdown.Parse(name, data)
		if _, typed := page.Data["type"]; path.Ext(name) == ".yaml" && !typed && page.Unreadable == "" {
			return nil
		}
	}

	return page
}
