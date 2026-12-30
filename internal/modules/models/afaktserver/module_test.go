// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/models/afaktserver"
)

func TestNewIncomplete(t *testing.T) {
	t.Parallel()

	var none afaktserver.Deps

	_, err := afaktserver.New(none)
	if err == nil {
		t.Error("New took no database, secrets, project, or log")
	}
}
