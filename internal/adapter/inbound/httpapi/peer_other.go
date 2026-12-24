// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux && !darwin

package httpapi

import "errors"

func peerUID(uintptr) (int, error) { return 0, errors.ErrUnsupported }
