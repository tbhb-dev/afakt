// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package data holds the schema of the data of each secret type, one file for each, with the type's name.
package data

import "embed"

// Schemas holds the folder's schema files, to check data against. The joined file of the API doesn't have them.
//
//go:embed *.json
var Schemas embed.FS
