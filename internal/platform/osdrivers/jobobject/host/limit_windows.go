// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host

import "go.tbhb.dev/afakt/internal/platform/osdrivers/windows/jobobject"

// Limiting says whether this system has jobs that limit memory.
const Limiting = true

// Limits is [jobobject.Limits].
type Limits = jobobject.Limits

// Limited is [jobobject.Limited].
type Limited = jobobject.Limited

// NewLimited is [jobobject.NewLimited].
func NewLimited(limits Limits) (*Limited, error) { return jobobject.NewLimited(limits) }
