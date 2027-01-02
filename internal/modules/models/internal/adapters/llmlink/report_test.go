// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmlink"
)

func TestTimeout(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	llmlink.Timeout(faults.LogReporter{Log: slog.New(slog.NewTextHandler(&logs, nil))})(t.Context())

	if strings.Count(logs.String(), "fault=server-hangs") != 1 {
		t.Errorf("a timeout was reported as %q, want one server-hangs fault", &logs)
	}
}
