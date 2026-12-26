// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin

package secret

import (
	"context"
	"runtime"
)

// GroupsSupported reports whether the host can end a vendor's process group.
const GroupsSupported = runtime.GOOS != "windows"

// AgyMayReadUnifiedFile says that agy may read its sign-in from the file
// antigravity-oauth-token-unified. On Linux, agy 1.6.4 doesn't.
const AgyMayReadUnifiedFile = false

// VerifySignature accepts files on hosts that run tools without Apple code signing.
func VerifySignature(context.Context, string, string) bool { return GroupsSupported }
