// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import "go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmupstream"

// NewWithProvider is New with the way to the model provider, which a test replaces.
func NewWithProvider(deps Deps, upstream llmupstream.Options) (*Module, error) {
	return build(deps, upstream)
}
