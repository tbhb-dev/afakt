// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/faults"
)

func TestWorkerIdentityFailureAndRecovery(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	log := slog.New(slog.NewTextHandler(&out, nil))
	since := time.Unix(12, 0)
	faults.ReportWorkerIdentity(t.Context(), log, false, since, 1, "disk full")
	faults.ReportWorkerIdentity(t.Context(), log, true, since, 2, "disk full")

	for _, expected := range []string{
		"fault=worker-identity-unavailable", "state=unresolved", "state=ended", "last_error=\"disk full\"",
	} {
		if !strings.Contains(out.String(), expected) {
			t.Errorf("log lacks %q: %s", expected, out.String())
		}
	}
}
