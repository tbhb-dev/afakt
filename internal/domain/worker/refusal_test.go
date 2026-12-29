// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

func TestRefusalError(t *testing.T) {
	t.Parallel()

	var refused error = worker.RefusalError{Answer: "not-found"}

	if !strings.HasSuffix(refused.Error(), ": not-found") {
		t.Errorf("got %q", refused.Error())
	}
}
