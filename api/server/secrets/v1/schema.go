// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serversecretsv1 holds the schema of the data of each secret type, one file for each.
package serversecretsv1

import "embed"

// Schemas holds the folder's schema files, to check data against.
//
//go:embed *.json
var Schemas embed.FS
