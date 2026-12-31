// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

type fakeToken bool

func (t fakeToken) IsElevated() bool { return bool(t) }

func TestRefuseElevated(t *testing.T) {
	t.Parallel()

	err := process.RefuseElevated(fakeToken(true))
	if !errors.Is(err, process.ErrElevated) {
		t.Errorf("RefuseElevated(elevated) = %v; want %v", err, process.ErrElevated)
	}

	err = process.RefuseElevated(fakeToken(false))
	if err != nil {
		t.Errorf("RefuseElevated(not elevated) = %v; want nil", err)
	}

	// This process may be elevated on Windows, so only the call is checked here.
	_ = process.RefuseElevated(process.Self())
}
