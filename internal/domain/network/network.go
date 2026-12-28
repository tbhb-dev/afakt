// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package network defines where a workload's connections go, and why one is refused.
package network

import (
	"errors"
	"slices"
	"strings"
)

const (
	// Zone holds the names that belong to afakt. None of them is ever resolved.
	Zone = "afakt.internal"
	// ModelName is the name of the model proxy in a workload.
	ModelName = "llm." + Zone
	// AgyOAuthHost gives out Google's tokens. The model proxy answers in its place in
	// a workload with an agy profile.
	AgyOAuthHost = "oauth2.googleapis.com"

	modelPort = 443
)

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
// answers for [ModelName] and tokenHosts. Only their exact spelling leads there.
func RouteTo(name string, port uint16, tokenHosts ...string) Route {
	if port == modelPort && (name == ModelName || slices.Contains(tokenHosts, name)) {
		return Model
	}

	// The public dialer also folds case and removes one final dot.
	if slices.Contains(tokenHosts, strings.TrimSuffix(strings.ToLower(name), ".")) {
		return Nowhere
	}

	return Outside
}

var (
	// ErrDenied reports that a workload may not connect to a destination.
	ErrDenied = errors.New("egress destination denied")
	// ErrInvalidTarget reports a name or a port that no connection can have.
	ErrInvalidTarget = errors.New("invalid egress target")
)

// DeniedError is the [ErrDenied] for an address.
type DeniedError struct {
	// Kind says in a fixed text what the address is, such as "private address".
	Kind string
	// Reason wraps ErrDenied, and has the address and the rule.
	Reason error
}

func (e *DeniedError) Error() string { return e.Reason.Error() }

// Unwrap returns Reason.
func (e *DeniedError) Unwrap() error { return e.Reason }
