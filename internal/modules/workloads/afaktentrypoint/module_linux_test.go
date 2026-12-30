// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktentrypoint_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/afaktentrypoint"
)

func TestModuleRunRejectsMissingArgs(t *testing.T) {
	t.Parallel()

	var module afaktentrypoint.Module

	code, err := module.Run(nil)
	if code != 125 || err == nil {
		t.Fatalf("got code=%d err=%v, want code=125 and non-nil error", code, err)
	}
}
