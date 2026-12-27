// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releasesigner wires the signer of release-list and release-root.
package releasesigner

import (
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
)

// New returns a signer for the release list and its root file.
func New() releaselist.Signer { return releaselist.Signer{Now: time.Now} }
