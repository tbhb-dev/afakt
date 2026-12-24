// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin && !linux

package cliprompt

import (
	"context"
	"errors"
	"fmt"
)

// Secret is unsupported on this platform. Callers should explain both finish
// keys in prompt on supported platforms.
func (s *Session) Secret(context.Context, string) ([]byte, error) {
	return nil, fmt.Errorf("read secret: %w", errors.ErrUnsupported)
}
