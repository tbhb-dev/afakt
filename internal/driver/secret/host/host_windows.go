// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks what secret providers need of the system that a program is
// built for.
package host

import (
	"context"

	system "go.tbhb.dev/afakt/internal/driver/windows"
)

// GroupsSupported reports whether the host can end a vendor's process group.
const GroupsSupported = system.GroupsSupported

// VerifySignature checks a vendor's requested signature on this host.
func VerifySignature(ctx context.Context, path, requirement string) bool {
	return system.VerifySignature(ctx, path, requirement)
}
