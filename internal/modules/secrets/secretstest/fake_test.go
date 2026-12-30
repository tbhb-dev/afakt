// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstest_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
)

func TestFake(t *testing.T) {
	t.Parallel()

	for _, maxBytes := range []int{0, 2560} {
		// One store for all cases shows that each one deletes its items.
		fake := secretstest.NewFake(maxBytes)

		secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
			return secretstoretest.Fixture{
				Store:  fake,
				Lock:   func(*testing.T) { fake.Fail(secrets.ErrSecretStoreLocked) },
				Unlock: func(*testing.T) { fake.Fail(nil) },
			}
		})
	}
}
