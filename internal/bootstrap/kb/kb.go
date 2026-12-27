// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb connects the knowledge base commands with Git, Markdown and CUE.
package kb

import (
	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
	"go.tbhb.dev/afakt/internal/adapter/outbound/kbcue"
	"go.tbhb.dev/afakt/internal/adapter/outbound/kbmarkdown"
	"go.tbhb.dev/afakt/internal/app/kb"
)

// New returns the reader that all knowledge base commands share.
func New() *kb.Reader {
	return kb.NewReader(gitsnapshot.Sources{}, kbmarkdown.Parsers{}, kbcue.Schemas{})
}
