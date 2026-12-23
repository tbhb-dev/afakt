// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guestv1 holds the messages between a guest and its host. The JSON files define them. Bazel writes
// types.gen.go from those files, and go generate writes the same file for the other Go tools.
package guestv1

import "embed"

// Schemas holds the folder's schema files, to check a message against.
//
//go:embed *.json
var Schemas embed.FS

//go:generate go run ../../../cmd/apigen -api ../.. -folder guest/v1 -schema gen/schema.json -openapi gen/openapi.json
//go:generate go -C ../../../third_party/oapi-codegen tool oapi-codegen -config ../../api/oapi-codegen.yaml -package guestv1 -o ../../api/guest/v1/types.gen.go ../../api/guest/v1/gen/openapi.json
//go:generate go run ../../../cmd/apigen -format types.gen.go
