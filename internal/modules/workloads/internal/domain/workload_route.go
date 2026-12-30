// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

const modelPort = 443

// Route is where a connection of a workload goes.
type Route int

const (
	// Nowhere is for a token host on another port or in another spelling.
	Nowhere Route = iota
	// Model is the workload's model proxy.
	Model
	// Outside is every other destination.
	Outside
)

// RouteTo returns the route to a name and a port in a workload whose model proxy
// answers for [egress.ModelName] and tokenHosts. Only their exact spelling leads there.
func RouteTo(name string, port uint16, tokenHosts ...string) Route {
	if port == modelPort && (name == egress.ModelName || slices.Contains(tokenHosts, name)) {
		return Model
	}

	// The public dialer also folds case and removes one final dot.
	if slices.Contains(tokenHosts, strings.TrimSuffix(strings.ToLower(name), ".")) {
		return Nowhere
	}

	return Outside
}
