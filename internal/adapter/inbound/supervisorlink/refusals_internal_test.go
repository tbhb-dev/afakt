// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"bytes"
	"io"
	"log/slog"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Safety: over any order of answers, the log gets one line for each worker and reason,
// and a new one when the reason changes or after a report that worked.
func TestRefusalLines(t *testing.T) {
	t.Parallel()

	// What happens to a report, where "" is one that works.
	outcomes := map[string]error{"": nil, "taken": worker.ErrNameInUse, "down": io.ErrClosedPipe}

	var nothing worker.Answer

	rapid.Check(t, func(trial *rapid.T) {
		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		refused, last := newRefusals(), map[string]string{}
		want := 0

		for range rapid.IntRange(1, 30).Draw(trial, "answers") {
			identifier := rapid.SampledFrom([]string{"a", "b", ""}).Draw(trial, "worker")
			code := rapid.SampledFrom([]string{"", "taken", "down"}).
				Draw(trial, "code")

			if code != "" && last[identifier] != code {
				want++
			}

			last[identifier] = code
			if code == "" {
				last[""] = "" // A report that works also ends an outage without IDs.
			}

			refused.answerReport(
				t.Context(),
				log,
				httptest.NewRecorder(),
				identifier,
				nothing,
				outcomes[code],
			)

			if got := strings.Count(logs.String(), "refused a worker's request"); got != want {
				trial.Fatalf("%d lines, want %d: %s", got, want, &logs)
			}
		}
	})
}

// Safety: made-up IDs don't grow the memory past its limit.
func TestRefusalsBounded(t *testing.T) {
	t.Parallel()

	refused := newRefusals()

	for i := range 3 * refusalLimit {
		if !refused.news(strconv.Itoa(i), "name-in-use") {
			t.Fatalf("no line for worker %d", i)
		}

		if len(refused.last) > refusalLimit {
			t.Fatalf("%d workers in memory", len(refused.last))
		}
	}
}
