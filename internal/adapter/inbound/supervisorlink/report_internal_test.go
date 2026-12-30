// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const bareReport = `{"id":"worker_01kc000000e008000000000001","name":"studio","version":"dev",
	"run":3,"sequence":1,"labels":{"os":"linux","architecture":"amd64","hypervisor":""},
	"capacity":{"cpus":4,"memory":"8GiB","workloads":2},
	"allocatable":{"cpus":2,"memory":"4GiB","workloads":1},"workloadOverhead":{"memory":"1MiB"},
	"conditions":[{"type":"Ready","status":"True","reason":""}]`

func checkerOf(tb testing.TB) *wirecheck.Checker {
	tb.Helper()

	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		tb.Fatal(err)
	}

	return checker.Within(reportLimit)
}

// entries is a report with this many starts.
func entries(count int) string {
	one := `{"id":"` + partStart + `","reservation":2,"phase":"Preparing","progress":7}`
	all := strings.TrimSuffix(strings.Repeat(one+",", count), ",")

	return bareReport + `,"starts":[` + all + `],"complete":true,"control":4}`
}

// A report without starts stays valid.
func TestDecodeBareReport(t *testing.T) {
	t.Parallel()

	bare, valid := decodeReport(checkerOf(t), []byte(bareReport+"}"))
	if !valid || len(bare.Starts) != 0 || bare.Complete || bare.Control != nil {
		t.Errorf("without starts: %t %+v", valid, bare)
	}
}

// A report with more starts than the bound is refused as a whole.
func TestDecodeStarts(t *testing.T) {
	t.Parallel()

	const bound = 128

	checker := checkerOf(t)
	want := worker.StartReport{
		ID: partStart, Reservation: 2, Phase: worker.Preparing, StartedAt: time.Time{},
		Progress: new(int64(7)),
	}

	full, valid := decodeReport(checker, []byte(entries(bound)))
	if !valid || len(full.Starts) != bound || !reflect.DeepEqual(full.Starts[0], want) {
		t.Errorf("a full list: %t %d starts", valid, len(full.Starts))
	}

	if !full.Complete || full.Control == nil || *full.Control != 4 {
		t.Errorf("got complete %t and the control number %v", full.Complete, full.Control)
	}

	_, valid = decodeReport(checker, []byte(entries(bound+1)))
	if valid {
		t.Error("took a report beyond the bound")
	}
}

func TestDecodeStartsRefusals(t *testing.T) {
	t.Parallel()

	checker := checkerOf(t)
	started := strings.Replace(entries(1), `"progress":7`,
		`"startedAt":"2026-12-02T03:00:00.5+02:00"`, 1)
	then := time.Date(2026, 12, 2, 1, 0, 0, 5e8, time.UTC)

	timed, valid := decodeReport(checker, []byte(started))
	if !valid || !timed.Starts[0].StartedAt.Equal(then) {
		t.Errorf("a started time: %t %+v", valid, timed.Starts)
	}

	refused := [][2]string{
		{`"progress":7`, `"startedAt":"yesterday"`},
		{`"reservation":2`, `"reservation":0`},
		{`"Preparing"`, `"Sleeping"`},
		{`"Preparing"`, `"preparing"`}, // The old spelling.
		{partStart, partWorker},
		{`"control":4`, `"control":-1`},
	}
	for _, change := range refused {
		body := strings.Replace(entries(1), change[0], change[1], 1)

		_, valid = decodeReport(checker, []byte(body))
		if valid {
			t.Errorf("took %s", change[1])
		}
	}
}

// Whatever a worker sends, the decoder either refuses it or returns a report
// within its limits.
func FuzzDecodeReport(f *testing.F) {
	f.Add(bareReport + "}")
	f.Add(entries(2))
	f.Add(strings.Replace(entries(1), `"progress":7`, `"startedAt":"0001-01-01T00:00:00Z"`, 1))
	f.Add(fmt.Sprintf("%s,%q:null}", bareReport, "starts"))

	checker := checkerOf(f)

	f.Fuzz(func(t *testing.T, raw string) {
		report, valid := decodeReport(checker, []byte(raw))
		if !valid {
			return
		}

		const bound = 128

		if len(report.Starts) > bound || report.Control != nil && *report.Control < 0 {
			t.Fatalf("got %+v from %q", report, raw)
		}

		for _, start := range report.Starts {
			if start.Reservation < 1 || start.Reservation > maxNumber || start.ID == "" {
				t.Fatalf("got the start %+v from %q", start, raw)
			}
		}
	})
}

func TestReportSaveError(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	writer := httptest.NewRecorder()
	log := slog.New(slog.NewTextHandler(&logs, nil))

	var nothing worker.Answer

	newRefusals().answerReport(t.Context(), log, writer, "worker", nothing, io.ErrClosedPipe)

	if writer.Code != http.StatusServiceUnavailable ||
		!strings.Contains(logs.String(), io.ErrClosedPipe.Error()) ||
		!strings.Contains(writer.Body.String(), "DatabaseUnavailable") ||
		strings.Contains(writer.Body.String(), io.ErrClosedPipe.Error()) {
		t.Errorf("log %s, answer %d %s", &logs, writer.Code, writer.Body)
	}
}
