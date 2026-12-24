// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux && !darwin

package process

import "errors"

// PeerUID fails, because this system can't say who connects.
func PeerUID(uintptr) (int, error) { return 0, errors.ErrUnsupported }
