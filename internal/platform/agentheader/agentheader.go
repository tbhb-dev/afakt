// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentheader is the form of the header that says which agent ran a command, as
// RFC 0027 gives it under "The header". What it says is a claim, which a program can omit
// or invent.
package agentheader

import (
	"slices"
	"strings"

	"go.tbhb.dev/afakt/sdk/go/common"
)

// Name is the name of the header.
const Name = common.AgentHeader

const (
	longestValue  = 128
	longestHeader = 1024
)

// Claims are the fields of the header. A field that's empty isn't in it.
type Claims struct {
	// Harness is the only field that every header has.
	Harness string //exhaustruct:optional
	// Session is the root session, and Subagent the agent's own ID, if that differs.
	Session  string //exhaustruct:optional
	Subagent string //exhaustruct:optional
	Model    string //exhaustruct:optional
	Effort   string //exhaustruct:optional
	Surface  string //exhaustruct:optional
}

type field struct {
	key   string
	value *string
}

// fields returns the fields of claims in the order of the header.
func fields(claims *Claims) []field {
	return []field{
		{"harness", &claims.Harness},
		{"session", &claims.Session},
		{"subagent", &claims.Subagent},
		{"model", &claims.Model},
		{"effort", &claims.Effort},
		{"surface", &claims.Surface},
	}
}

// Format returns the value of the header for claims. It drops a value that breaks a
// limit, and returns nothing without a harness. Six values of the longest length fit the
// limit of the header.
func Format(claims Claims) string {
	var pairs []string

	for _, each := range fields(&claims) {
		if usable(each.key, *each.value) {
			pairs = append(pairs, each.key+"="+*each.value)
		} else if each.value == &claims.Harness {
			return ""
		}
	}

	return strings.Join(pairs, ";")
}

// Parse takes what it can from the value of a header. It skips a bad pair, an unknown or
// repeated key, and what's past the limit, also a pair that the limit cuts.
func Parse(header string) Claims {
	var claims Claims

	if len(header) > longestHeader {
		header = header[:max(strings.LastIndexByte(header[:longestHeader+1], ';'), 0)]
	}

	all := fields(&claims)

	for pair := range strings.SplitSeq(header, ";") {
		key, value, _ := strings.Cut(pair, "=")
		at := slices.IndexFunc(all, func(each field) bool { return each.key == key })

		if at >= 0 && *all[at].value == "" && usable(key, value) {
			*all[at].value = value
		}
	}

	return claims
}

// usable says whether a value keeps the limits: at most 128 visible ASCII characters,
// without ; and the comma, and for effort, one of the words of the commit trailers.
func usable(key, value string) bool {
	refused := func(r rune) bool { return r < '!' || r > '~' || r == ';' || r == ',' }
	if value == "" || len(value) > longestValue || strings.ContainsFunc(value, refused) {
		return false
	}

	return key != "effort" ||
		slices.Contains([]string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}, value)
}
