// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package secretsv1 holds the data of each type of secret. The JSON file with a type's name defines its fields. Bazel
// writes types.gen.go from those files, and go generate has it copy the file here for the other Go tools.
package secretsv1

import "embed"

// Schemas holds the folder's schema files, to check the data of a secret against.
//
//go:embed *.json
var Schemas embed.FS

//go:generate bazel run :generate
