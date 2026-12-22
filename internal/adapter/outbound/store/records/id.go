// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
)

func newID(prefix string) string {
	return typeid.New(prefix, time.Now())
}
