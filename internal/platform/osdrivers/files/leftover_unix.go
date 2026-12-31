// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import "context"

// The listener replaces the socket, after checks of its owner and folder.
func removeLeftoverSocket(context.Context, string, Dial) error { return nil }
