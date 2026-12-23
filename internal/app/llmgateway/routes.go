// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"net/http"
	"slices"
)

type route struct{ method, target string }

// claudeRoutes are what a Claude Code sign-in may reach. A target is compared as
// it was sent, with no cleaning, so no other spelling of a path matches.
var claudeRoutes = []route{ //nolint:gochecknoglobals // The route table.
	{http.MethodPost, "/v1/messages?beta=true"},
}

func allowed(method, target string) bool {
	return slices.Contains(claudeRoutes, route{method, target})
}
