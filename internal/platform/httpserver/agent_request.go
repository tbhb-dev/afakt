// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
)

// agentContext assigns claims the source of the listener that received them.
func (s *Server) agentContext(ctx context.Context, header http.Header) context.Context {
	if s.opts.AgentSource == "" {
		return ctx
	}

	return agentheader.WithRequest(ctx, s.opts.AgentSource, header.Get(agentheader.Name))
}
