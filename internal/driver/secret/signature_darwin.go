// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"context"

	"go.tbhb.dev/afakt/internal/driver/macos"
)

// GroupsSupported reports whether the host can end a vendor's process group.
const GroupsSupported = true

// AgyMayReadUnifiedFile says that agy may read its sign-in from the file
// antigravity-oauth-token-unified. Nobody has checked which file agy reads on a Mac.
const AgyMayReadUnifiedFile = true

// VerifySignature checks a vendor's requested signature on this host.
func VerifySignature(ctx context.Context, path, requirement string) bool {
	return requirement == "" || macos.VerifySignature(ctx, path, requirement)
}
