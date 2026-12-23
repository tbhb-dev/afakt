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

	for move, want := range map[[2]secret.State]error{
		{secret.Unchecked, secret.Ready}: nil,
		{secret.Deleted, secret.Deleted}: nil,
		{secret.Deleted, secret.Ready}:   secret.ErrTransition,
		{secret.Missing, secret.Ready}:   secret.ErrTransition,
	} {
		err := secret.CheckTransition(move[0], move[1])
		if !errors.Is(err, want) {
			t.Errorf("transition %q: got %v, want %v", move, err, want)
		}
	}
}
