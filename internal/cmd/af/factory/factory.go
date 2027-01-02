// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies the dependencies of af commands.
package factory

import (
	"context"
	"io"
	"time"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

// Factory holds the streams, environment lookup, build label, random bytes of new IDs,
// and reader of the knowledge base for one invocation.
type Factory struct {
	Refused        func(list, text string) (string, error)
	LogRefusal     func(line string)
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Version        string
	IDBytes        func() [10]byte

	// app/kb describes these five.
	Load func(
		ctx context.Context, dir, tree string, pages []string, changed func(page string) bool,
	) (kblint.Report, *kb.Corpus, error)
	Changed  func(ctx context.Context, dir, file string, since time.Time) (string, func(page string) bool)
	Query    func(ctx context.Context, dir, tree string, filters []string) (kbquery.Answer, error)
	Assemble func(ctx context.Context, dir, rev string, code, ids []string) (kbquery.Context, error)
	Export   func(ctx context.Context, dir, rev string, filters []string) (kbquery.Export, error)
}
