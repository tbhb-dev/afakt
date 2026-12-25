// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin || !cgo

package host_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/secret"
	"go.tbhb.dev/afakt/internal/driver/secret/host"
)

func TestUnavailable(t *testing.T) {
	t.Parallel()

	var none secret.Capabilities

	can, err := host.New().Status(t.Context())
	if !errors.Is(err, secret.ErrUnavailable) || can != none {
		t.Errorf("Status = %+v, %v, want unavailable without capabilities", can, err)
	}
}
