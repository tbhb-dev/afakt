// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

//nolint:testpackage // One test reads statuses, and one turns prompts off.
package macos

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

func TestKeychainStatusErrors(t *testing.T) {
	t.Parallel()

	for code, want := range map[int32]error{
		0:      nil,
		-128:   secret.ErrDenied,      // errSecUserCanceled
		-25244: secret.ErrDenied,      // errSecInvalidOwnerEdit
		-25291: secret.ErrUnavailable, // errSecNotAvailable
		-25293: secret.ErrDenied,      // errSecAuthFailed
		-25299: secret.ErrExists,
		-25300: secret.ErrNotFound,
		-25308: secret.ErrDenied, // errSecInteractionNotAllowed
	} {
		if err := status(code); !errors.Is(err, want) {
			t.Errorf("status(%d) = %v, want %v", code, err, want)
		}
	}
}
