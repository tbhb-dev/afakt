// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package controlwire

import (
	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/platform/strictjson"
)

const maxDepth = 32

// NewChecker compiles the guest schemas with the control message limits.
func NewChecker() (*strictjson.Checker, error) {
	return strictjson.New(guestv1.Schemas, strictjson.Limits{Bytes: MaxMessage, Depth: maxDepth})
}
