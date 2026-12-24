// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin && !linux

package cliprompt

import (
	"errors"
	"time"
)

// usable reports whether readFor can wait for fd. No other system has it yet.
func usable(int) bool { return false }

func readFor(int, time.Duration, []byte) (int, error) { return 0, errors.ErrUnsupported }
