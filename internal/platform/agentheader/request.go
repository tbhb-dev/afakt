// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentheader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

// Source is the listener's classification of a request's claims.
type Source string

// Sources are the kinds of listener that take claims.
const (
	Client Source = "client"
	Guest  Source = "guest"
)

type requestKey struct{}

type requestClaims struct {
	claims Claims
	source Source
}

// WithRequest reads a header and carries its claims with the request.
func WithRequest(ctx context.Context, source Source, header string) context.Context {
	return context.WithValue(
		ctx,
		requestKey{},
		requestClaims{claims: Parse(header), source: source},
	)
}

// FromContext returns a request's claims and their source. A context without claims
// returns the zero value of both.
func FromContext(ctx context.Context) (Claims, Source) {
	request, _ := ctx.Value(requestKey{}).(requestClaims)
	if request.claims == (Claims{}) {
		return Claims{}, ""
	}

	return request.claims, request.source
}

// HashID returns the hash of a session or subagent ID in the form of a commit trailer.
func HashID(id string) string {
	if id == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(id))

	return "sha-256-64:" + hex.EncodeToString(sum[:8])
}

// Claim is one name and value supplied by a request, labelled with the source its
// listener assigned.
type Claim struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Source Source `json:"sourceName"`
}

// RequestFields returns the claims of this request in the form kept by the server.
func RequestFields(ctx context.Context) []Claim {
	claims, source := FromContext(ctx)

	var saved []Claim

	add := func(name, value string) {
		if value != "" {
			saved = append(saved, Claim{Name: "agent." + name, Value: value, Source: source})
		}
	}

	for _, pair := range fields(&claims) {
		add(pair.key, *pair.value)
	}

	add("session_hash", HashID(claims.Session))
	add("subagent_hash", HashID(claims.Subagent))

	return saved
}
