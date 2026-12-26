// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package linux provides facilities of the Linux host.
package linux

import "context"

// GroupsSupported reports whether the host can end a vendor's process group.
const GroupsSupported = true

// VerifySignature accepts every file, because Linux runs tools without Apple
// code signing.
func VerifySignature(context.Context, string, string) bool { return true }
