// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package windows provides facilities of the Windows host.
package windows

import "context"

// GroupsSupported reports whether the host can end a vendor's process group.
const GroupsSupported = false

// VerifySignature refuses every file, because afakt runs no vendor's tool here.
func VerifySignature(context.Context, string, string) bool { return false }
