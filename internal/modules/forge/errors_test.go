// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/forge"
)

func TestTakenError(t *testing.T) {
	t.Parallel()

	var err error = forge.TakenError{SameProject: true}

	taken, ok := errors.AsType[forge.TakenError](err)
	if !ok || !taken.SameProject || !errors.Is(err, forge.ErrRepositoryTaken) ||
		err.Error() != forge.ErrRepositoryTaken.Error() {
		t.Errorf("TakenError: %+v, %v", taken, err)
	}
}
