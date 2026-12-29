// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	partStart  = "workload_start_01kc000000e008000000000001"
	partWorker = "worker_01kc000000e008000000000002"
)

func partQuery() string {
	return "id=" + partWorker + "&run=3&reservation=4&stream=stderr&offset=5&digest=" +
		workload.Digest([]byte("bytes"))
}

// Whatever a worker sends, the decoder either refuses it or returns a part that
// spells the same request.
func FuzzDecodePart(f *testing.F) {
	f.Add(partStart, partQuery())
	f.Add("01kc000000e008000000000001", strings.Replace(partQuery(), "run=3", "run=0", 1))
	f.Add(partStart, partQuery()+"&run=3")
	f.Add("..", "%zz")

	f.Fuzz(func(t *testing.T, start, query string) {
		part, valid := decodePart(start, query)
		if !valid {
			return
		}

		if !within(part) {
			t.Fatalf("got %+v from %q", part, query)
		}

		spelled := fmt.Sprintf("id=%s&run=%d&reservation=%d&stream=%s&offset=%d&digest=%s",
			part.WorkerID, part.Run, part.Reservation, part.Stream, part.Offset, part.Digest)

		again, valid := decodePart(part.StartID, spelled)
		if !valid || again != part {
			t.Fatalf("got %+v, then %+v", part, again)
		}
	})
}

// within says whether every value of a part is one that the server takes.
func within(part workload.OutputPart) bool {
	numbers := part.Run >= 1 && part.Run <= maxNumber &&
		part.Reservation >= 1 && part.Reservation <= maxNumber &&
		part.Offset >= 0 && part.Offset <= maxNumber

	return numbers && (part.Stream == workload.Stdout || part.Stream == workload.Stderr)
}

func assertRefusal(t *testing.T, status int) {
	t.Helper()

	if status < http.StatusBadRequest {
		t.Errorf("got %d, want a refusal", status)
	}
}

func checkRefused(t *testing.T, status int, code string, post func() (int, string)) {
	t.Helper()

	got, body := post()
	if got != status || !strings.Contains(body, `"code":"`+code+`"`) {
		t.Errorf("got %d %s, want %d %s", got, body, status, code)
	}
}

// outputsFake answers each part with err, and keeps what it got.
type outputsFake struct {
	part workload.OutputPart
	body string
	err  error
}

func (o *outputsFake) StoreOutput(
	_ context.Context, part workload.OutputPart, body io.Reader,
) (workload.OutputAnswer, error) {
	data, err := io.ReadAll(body)
	o.part, o.body = part, string(data)

	return workload.OutputAnswer{NextOffset: 10, Stop: true}, errors.Join(o.err, err)
}

func TestOutputRoute(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	sent := partQuery()
	fake := new(outputsFake)
	log := slog.New(slog.NewTextHandler(&logged, nil))
	post := func(outputs Outputs, query string) (int, string) {
		mux := http.NewServeMux()
		mux.Handle("POST /v1/starts/{id}/output", output(log, outputs, time.Minute))

		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"/v1/starts/"+partStart+"/output?"+query, strings.NewReader("bytes")))

		return recorder.Code, recorder.Body.String()
	}

	code, body := post(fake, sent)
	if code != http.StatusOK || body != `{"next_offset":10,"stop":true}` || fake.body != "bytes" ||
		fake.part.StartID != partStart || fake.part.WorkerID != partWorker || fake.part.Offset != 5 {
		t.Errorf("got %d %s for %+v", code, body, fake.part)
	}

	for want, row := range map[string]struct {
		status int
		err    error
	}{
		codeNotFound:                {http.StatusNotFound, workload.ErrNotFound},
		"output-not-accepted":       {http.StatusConflict, workload.ErrOutputRefused},
		"output-conflict":           {http.StatusConflict, workload.ErrOutputConflict},
		"content-size-mismatch":     {http.StatusBadRequest, workload.ErrContentSize},
		"content-digest-mismatch":   {http.StatusBadRequest, workload.ErrContentDigest},
		"content-store-full":        {http.StatusInsufficientStorage, workload.ErrContentStoreFull},
		"content-store-unavailable": {http.StatusServiceUnavailable, workload.ErrContentStoreUnavailable},
		codeNoDatabase:              {http.StatusServiceUnavailable, context.DeadlineExceeded},
	} {
		fake.err = row.err
		checkRefused(t, row.status, want, func() (int, string) { return post(fake, sent) })
	}

	// An invalid query, and a server without the lock of its database.
	for query, outputs := range map[string]Outputs{"run=1": fake, sent: nil} {
		refused, _ := post(outputs, query)
		assertRefusal(t, refused)
	}

	if strings.Contains(logged.String(), "bytes") {
		t.Errorf("a log line has the output: %s", logged.String())
	}
}
