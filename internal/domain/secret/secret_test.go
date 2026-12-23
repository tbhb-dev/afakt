// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

func TestCheckTransition(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		from, next secret.State
		want       error
	}{
		{secret.Unchecked, secret.Ready, nil},
		{secret.Deleted, secret.Deleted, nil},
		{secret.Deleted, secret.Ready, secret.ErrTransition},
		{secret.Missing, secret.Ready, secret.ErrTransition},
	} {
		err := secret.CheckTransition(row.from, row.next)
		if !errors.Is(err, row.want) {
			t.Errorf("transition %q to %q: got %v, want %v", row.from, row.next, err, row.want)
		}
	}
}
