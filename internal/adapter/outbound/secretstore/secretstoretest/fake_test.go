// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstoretest_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/domain/port"
)

func TestFake(t *testing.T) {
	t.Parallel()

	for _, maxBytes := range []int{0, 2560} {
		secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
			fake := secretstoretest.NewFake(maxBytes)

			return secretstoretest.Fixture{
				Store: fake,
				Lock:  func(*testing.T) { fake.Fail(port.ErrSecretStoreLocked) },
			}
		})
	}
}
