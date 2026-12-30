// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb connects the knowledge base commands with Git, Markdown and CUE.
package af

import (
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/gitsnapshot"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/kbcue"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/kbmarkdown"
	kb "go.tbhb.dev/afakt/internal/modules/knowledge/internal/app"
)

// New returns the reader that all knowledge base commands share.
func New() *kb.Reader {
	return kb.NewReader(gitsnapshot.Sources{}, kbmarkdown.Parsers{}, kbcue.Schemas{})
}
