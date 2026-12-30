// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package egress has the names that a workload's connections go by.
package egress

const (
	// Zone holds the names that belong to afakt. None of them is ever resolved.
	Zone = "afakt.internal"
	// ModelName is the name of the model proxy in a workload.
	ModelName = "llm." + Zone
	// AgyOAuthHost gives out Google's tokens. The model proxy answers in its place in
	// a workload with an agy profile.
	AgyOAuthHost = "oauth2.googleapis.com"
)
