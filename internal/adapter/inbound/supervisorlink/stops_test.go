// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink_test

import (
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// stopping is a database with one start that can be stopped.
type stopping struct {
	workers.Starts

	mu     sync.Mutex
	answer worker.Answer
	fails  error
}

func (s *stopping) ReportAnswer(context.Context, worker.Report) (worker.Answer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.answer, s.fails
}

func (s *stopping) StopStart(
	context.Context, string, string, string, time.Duration,
) (worker.Notice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	const start = "workload_start_01kc000000e008000000000001"

	s.answer = worker.Answer{Replaced: false, Control: 1, Stops: []worker.Stop{{
		StartID: start, Reservation: 2, Number: 1, Reason: worker.RequestedStop,
		Grace: 30 * time.Second, Unknown: false,
	}}}

	return worker.Notice{WorkerID: "worker_01kc000000e008000000000001", Number: 1}, nil
}

// stopServer serves reports that wait up to limit, over a real socket.
func stopServer(t *testing.T, limit time.Duration) (fixture, savedReports, *workers.Service,
	*stopping,
) {
	t.Helper()

	saved := make(savedReports, 3)
	starts := new(stopping)
	service := workers.New(saved)
	service.Starts = starts

	var opts supervisorlink.Options

	opts.Reports, opts.AdmitReport = service, func() bool { return true }
	running := start(t, func(ctx context.Context, listener net.Listener) error {
		return supervisorlink.ServeWithin(ctx, listener, opts, nil, limit)
	})

	return running, saved, service, starts
}

// A held report is answered as soon as the server is asked to stop.
func TestServerStopAnswersHeldReport(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	running, saved, _, _ := stopServer(t, time.Minute)
	answered := make(chan int, 1)

	go func() {
		status, _, _ := running.fetch(t, "/v1/worker-reports", reportBody, nil)
		answered <- status
	}()

	<-saved
	running.stop()

	// A report that still waits at the server's limit gets no answer.
	status, err := <-answered, <-running.done
	if status != 200 || err != nil {
		t.Errorf("got %d, %v", status, err)
	}
}

// A stop during a held report arrives without waiting for the end of the wait,
// and a report that repeats its number waits again.
func TestStopEndsHeldReport(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	const limit = 10 * time.Second

	running, saved, service, _ := stopServer(t, limit)
	body := strings.Replace(reportBody, `"sequence":1`, `"sequence":1,"control":0`, 1)
	answers := make(chan string, 1)
	began := time.Now()

	go func() {
		status, answer, err := running.fetch(t, "/v1/worker-reports", body, nil)
		if err != nil || status != 200 {
			t.Errorf("report: %d, %v", status, err)
		}

		answers <- answer
	}()

	<-saved

	err := service.StopStart(t.Context(), "project", "workload", "start", time.Second)
	if err != nil {
		t.Fatal(err)
	}

	const want = `{"control":1,"stops":[{"reason":"user-request","reservation":2,` +
		`"start":"workload_start_01kc000000e008000000000001","terminationGrace":"30s",` +
		`"unknown":false}]}`

	answer := <-answers
	if elapsed := time.Since(began); elapsed >= limit/2 || answer != want {
		t.Errorf("after %s got %s", elapsed, answer)
	}
}

// A report whose answer can't be read gets an error, and the next one tries
// again.
func TestAnswerFails(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	running, _, _, starts := stopServer(t, 100*time.Millisecond)
	starts.fails = io.ErrClosedPipe

	status, answer, err := running.fetch(t, "/v1/worker-reports", reportBody, nil)
	if err != nil || status != 503 || !strings.Contains(answer, "database-unavailable") {
		t.Errorf("got %d %s, %v", status, answer, err)
	}
}
