// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReportSaveError(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	writer := httptest.NewRecorder()
	log := slog.New(slog.NewTextHandler(&logs, nil))
	newRefusals().answerReport(t.Context(), log, writer, "worker", io.ErrClosedPipe)

	if writer.Code != http.StatusServiceUnavailable ||
		!strings.Contains(logs.String(), io.ErrClosedPipe.Error()) ||
		!strings.Contains(writer.Body.String(), "database-unavailable") ||
		strings.Contains(writer.Body.String(), io.ErrClosedPipe.Error()) {
		t.Errorf("log %s, answer %d %s", &logs, writer.Code, writer.Body)
	}
}
