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

// VerifySignature accepts files on hosts that run tools without Apple code signing.
func VerifySignature(context.Context, string, string) bool { return GroupsSupported }
