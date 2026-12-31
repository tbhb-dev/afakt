// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package eventsv1 holds the bodies of afakt's events. The JSON files define them. Bazel writes types.gen.go from
// those files, and go generate has it copy the file here for the other Go tools.
package eventsv1

import "embed"

// Schemas holds the folder's schema files, to check a message against.
//
//go:embed *.json
var Schemas embed.FS

//go:generate bazel run :generate
