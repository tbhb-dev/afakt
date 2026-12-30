// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	launchID = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz"
	source   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	copied   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// pipe is a listener for the one connection that a download makes.
type pipe struct{ conns chan net.Conn }

func (p pipe) Accept() (net.Conn, error) {
	conn, ok := <-p.conns
	if !ok {
		return nil, net.ErrClosed
	}

	return conn, nil
}

func (pipe) Close() error   { return nil }
func (pipe) Addr() net.Addr { return new(net.UnixAddr) }

// download asks a server with this handler for the launch's repository.
func download(ctx context.Context, t *testing.T, handler http.HandlerFunc) (string, string, error) {
	t.Helper()

	listener := pipe{conns: make(chan net.Conn, 1)}
	client := NewLink(nil)
	client.open = func(context.Context) (net.Conn, error) {
		near, far := net.Pipe()
		listener.conns <- far

		return near, nil
	}

	var server http.Server

	server.Handler, server.Protocols = handler, client.protocols
	go func() { _ = server.Serve(listener) }()

	defer func() {
		close(listener.conns)

		_ = server.Close()
	}()

	info, file, err := client.LaunchRepository(ctx, launchID, source)
	if err != nil || file == nil {
		return "", "", err
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(file)
	if info.Size != int64(len(data)) || info.Source != source || info.Commit != copied {
		t.Errorf("got %+v with %d bytes", info, len(data))
	}

	return string(data), info.Format, err
}

// answer sends an answer that announces a size.
func answer(writer http.ResponseWriter, status int, from, commit, size, body string) {
	writer.Header().Set(sourceHeader, from)
	writer.Header().Set(commitHeader, commit)

	if size != "" {
		writer.Header().Set("Content-Length", size)
	}

	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, body)
	_ = http.NewResponseController(writer).Flush()
}

// Safety: only a whole bundle of the launch's own commit comes back.
func TestLaunchRepository(t *testing.T) {
	t.Parallel()

	const good, body = http.StatusOK, "bundle"

	long := strings.Repeat("c", 64)

	for name, test := range map[string]struct {
		status                   int
		source, copy, size, body string
		want                     string
	}{
		"whole":          {good, source, copied, "6", body, body},
		"short":          {good, source, copied, "7", body, ""},
		"long":           {good, source, copied, "5", body, ""},
		"no size":        {good, source, copied, "", body, ""},
		"empty":          {good, source, copied, "0", "", ""},
		"other source":   {good, copied, copied, "6", body, ""},
		"no source":      {good, "", copied, "6", body, ""},
		"no commit":      {good, source, "", "6", body, ""},
		"not an ID":      {good, source, strings.Repeat("B", 40), "6", body, ""},
		"other format":   {good, source, long, "6", body, ""},
		"unknown launch": {http.StatusNotFound, source, copied, "6", body, ""},
		"failed Git":     {http.StatusInternalServerError, source, copied, "6", body, ""},
		"redirect":       {http.StatusFound, source, copied, "6", body, ""},
	} {
		asked := make(chan string, 2)

		got, format, err := download(
			t.Context(),
			t,
			func(writer http.ResponseWriter, r *http.Request) {
				asked <- r.Method + " " + r.Proto + " " + r.URL.Path

				answer(writer, test.status, test.source, test.copy, test.size, test.body)
			},
		)
		if got != test.want || (err == nil) != (test.want != "") || err == nil && format != "sha1" {
			t.Errorf("%s: got %q in %q: %v", name, got, format, err)
		}

		request := <-asked
		if request != "GET HTTP/2.0 /v1/agent-launches/"+launchID+"/repository" || len(asked) != 0 {
			t.Errorf("%s: asked %q, and %d times more", name, request, len(asked))
		}
	}
}

// Liveness: a download ends 3 minutes after the request without an answer, 30 seconds
// after the last byte, or with ctx. One that goes on isn't cut off.
func TestLaunchRepositoryTime(t *testing.T) {
	t.Parallel()

	const parts, pause = 10, 29 * time.Second

	for name, test := range map[string]struct {
		limit  time.Duration
		answer func(http.ResponseWriter, *http.Request)
		took   time.Duration
		want   error
	}{
		"no answer": {time.Hour, func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}, bundleLimit, errQuiet},
		"no body": {time.Hour, func(writer http.ResponseWriter, r *http.Request) {
			answer(writer, http.StatusOK, source, copied, "6", "")
			<-r.Context().Done()
		}, quietLimit, errQuiet},
		"stops": {time.Hour, func(writer http.ResponseWriter, r *http.Request) {
			answer(writer, http.StatusOK, source, copied, "7", "bundle")
			<-r.Context().Done()
		}, quietLimit, errQuiet},
		"over": {time.Second, func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}, time.Second, context.DeadlineExceeded},
		"slow": {time.Hour, func(writer http.ResponseWriter, _ *http.Request) {
			answer(writer, http.StatusOK, source, copied, strconv.Itoa(parts), "")

			for range parts {
				time.Sleep(pause)

				_, _ = io.WriteString(writer, "x")
				_ = http.NewResponseController(writer).Flush()
			}
		}, parts * pause, nil},
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), test.limit)
			defer cancel()

			started := time.Now()
			got, _, err := download(ctx, t, test.answer)

			if took := time.Since(started); took != test.took || !errors.Is(err, test.want) ||
				test.want == nil && (err != nil || len(got) != parts) {
				t.Errorf("%s: %d bytes and %v after %v, want %v after %v",
					name, len(got), err, took, test.want, test.took)
			}
		})
	}
}

const workerName = "studio"

const nameConflict = `{"code":"name-in-use"}`

// checkReport wants the report of TestReport on the wire, with this condition.
func checkReport(t *testing.T, checker *wirecheck.Checker, req *http.Request, ready string) {
	t.Helper()

	const body = `{"id":"worker_01kc000000e008000000000001","name":"studio","version":"v1.2.3",
		"run":3,"sequence":1,"labels":{"os":"macos","architecture":"arm64","hypervisor":"vz"},
		"capacity":{"cpus":8,"memory":"32GiB","workloads":1},
		"allocatable":{"cpus":0,"memory":"0B","workloads":0},"workloadOverhead":{"memory":"512MiB"},
		"conditions":[%s],"starts":[],"complete":false}`

	var want serverv1.WorkerReport

	raw, read := io.ReadAll(req.Body)
	err := errors.Join(read, json.Unmarshal(fmt.Appendf(nil, body, ready), &want))
	got, invalid := wirecheck.Decode[serverv1.WorkerReport](checker, "WorkerReport", raw)

	if req.Method != http.MethodPost || req.RequestURI != "/v1/worker-reports" ||
		req.ProtoMajor != 2 || err != nil || invalid != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%s %s %s: %s, %v, %v", req.Method, req.RequestURI, req.Proto, raw, err, invalid)
	}
}

func TestReport(t *testing.T) {
	t.Parallel()

	var report worker.Report

	report.ID, report.Name, report.Version = workerID, workerName, "v1.2.3"
	report.OS, report.Architecture, report.Hypervisor = "macos", "arm64", "vz"
	report.Run, report.Sequence = 3, 1
	report.Capacity = worker.Resources{CPUs: 8, MemoryBytes: 32 << 30, Workloads: 1}
	report.OverheadMemoryBytes = 512 << 20

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	const ready = `{"type":"Ready","status":"true","reason":""}`

	for _, test := range []struct {
		status            int
		answer, code      string
		reason, condition string
	}{
		{200, "{}", "", "", ready},
		{
			200, "{}", "", "TakesNoLaunchesYet",
			`{"type":"Ready","status":"false","reason":"TakesNoLaunchesYet"}`,
		},
		{409, nameConflict, "conflict", "", ready},
		{409, `{"code":"other"}`, "other", "", ready},
		{503, nameConflict, "name-in-use", "", ready},
		{503, `{"code":"workers-unavailable"}`, "workers-unavailable", "", ready},
	} {
		report.NotReadyReason = test.reason
		listener := listen(t)
		client := NewLink(func() (string, error) { return listener.Addr().String(), nil })

		var server http.Server

		server.Protocols = client.protocols
		server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			checkReport(t, checker, req, test.condition)
			writer.WriteHeader(test.status)
			_, _ = io.WriteString(writer, test.answer)
		})

		go func() { _ = server.Serve(listener) }()

		err = sendReport(t.Context(), client, report)

		switch test.code {
		case "":
			requireOK(t, err)
		case "conflict":
			if !errors.Is(err, worker.ErrNameInUse) {
				t.Errorf("conflict: %v", err)
			}
		default:
			requireCode(t, err, test.code+":", "")
		}
	}
}

func TestReportConnection(t *testing.T) {
	t.Parallel()

	var report worker.Report

	listener := listen(t)
	client := NewLink(func() (string, error) { return listener.Addr().String(), nil })

	listener.SetUnlinkOnClose(false)
	requireOK(t, listener.Close())
	requireCode(t, sendReport(t.Context(), client, report), unreached, "")

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	_, path := serve(t, func(net.Conn) { cancel() })
	client = NewLink(func() (string, error) { return path, nil })

	err := sendReport(ctx, client, report)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
}

func TestReportLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var report worker.Report

		client := NewLink(nil)
		client.open = func(ctx context.Context) (net.Conn, error) {
			<-ctx.Done()

			return nil, ctx.Err()
		}

		start := time.Now()

		requireCode(t, sendReport(t.Context(), client, report), "server-timeout:", "")

		if took := time.Since(start); took != 20*time.Second {
			t.Errorf("report took %s", took)
		}
	})
}

// ends is one end of a connection, which notes its close.
type ends struct {
	net.Conn

	closed atomic.Bool
}

func (e *ends) Close() error {
	e.closed.Store(true)

	return e.Conn.Close()
}

func noted(conn net.Conn) *ends {
	end := new(ends)
	end.Conn = conn

	return end
}

// Safety: each report closes its connection on both sides, after an answer and
// after each kind of error, so that a day of reports leaves none open. synctest
// fails the test if a goroutine of a connection stays.
func TestReportCloses(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const accepts = "accepts"

		var (
			report worker.Report
			does   string
			conns  []*ends
		)

		listener := pipe{conns: make(chan net.Conn, 1)}
		client := NewLink(nil)
		client.open = func(context.Context) (net.Conn, error) {
			near, far := net.Pipe()
			conns = []*ends{noted(near), noted(far)}

			listener.conns <- conns[1]

			return conns[0], nil
		}

		var server http.Server

		server.Protocols = client.protocols
		server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			switch does {
			case accepts:
				_, _ = io.WriteString(writer, "{}")
			case "refuses":
				writer.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(writer, `{"code":"workers-unavailable"}`)
			case "garbles":
				_, _ = io.WriteString(writer, "<")
			case "breaks":
				panic(http.ErrAbortHandler)
			default: // It never answers.
				<-req.Context().Done()
			}
		})

		go func() { _ = server.Serve(listener) }()

		for _, does = range []string{accepts, "refuses", "garbles", "breaks", "hangs"} {
			err := sendReport(t.Context(), client, report)
			if (err == nil) != (does == accepts) {
				t.Errorf("a server that %s: %v", does, err)
			}

			synctest.Wait()

			if !conns[0].closed.Load() || !conns[1].closed.Load() {
				t.Errorf("a server that %s: open ends, client %t, server %t",
					does, !conns[0].closed.Load(), !conns[1].closed.Load())
			}
		}

		close(listener.conns)
		requireOK(t, server.Close())
	})
}

// reportBodies returns a client, and the body of each report that it sends.
func reportBodies(t *testing.T) (*Client, <-chan []byte) {
	t.Helper()

	bodies := make(chan []byte, 1)
	listener := pipe{conns: make(chan net.Conn, 1)}
	client := NewLink(nil)
	client.open = func(context.Context) (net.Conn, error) {
		near, far := net.Pipe()
		listener.conns <- far

		return near, nil
	}

	var server http.Server

	server.Protocols = client.protocols
	server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		body, read := io.ReadAll(req.Body)
		if read != nil {
			t.Error(read)
		}

		_, _ = io.WriteString(writer, "{}")

		bodies <- body
	})

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() {
		close(listener.conns)

		_ = server.Close()
	})

	return client, bodies
}

// drawReport draws a report with sizes of any value that the wire can hold.
func drawReport(trial *rapid.T) worker.Report {
	size := func(name string) worker.Resources {
		shift := rapid.IntRange(0, 40).Draw(trial, name+" unit")

		return worker.Resources{
			CPUs:        rapid.IntRange(0, 65535).Draw(trial, name+" cpus"),
			MemoryBytes: rapid.Int64Range(0, math.MaxInt64>>shift).Draw(trial, name) << shift,
			Workloads:   rapid.IntRange(0, 65535).Draw(trial, name+" workloads"),
		}
	}

	var report worker.Report

	report.ID, report.Name, report.Version = workerID, workerName, "v1.2.3"
	report.OS, report.Architecture, report.Run, report.Sequence = "linux", "amd64", 1, 1
	report.Capacity, report.Allocatable = size("capacity"), size("allocatable")
	report.OverheadMemoryBytes = size("overhead").MemoryBytes

	return report
}

// wireSize reads a size as the server does.
func wireSize(trial *rapid.T, size serverv1.WorkerResources) worker.Resources {
	memory, err := worker.ParseBytes(size.Memory)
	if err != nil {
		trial.Fatal(err)
	}

	return worker.Resources{CPUs: size.Cpus, MemoryBytes: memory, Workloads: size.Workloads}
}

// Safety: every size arrives with the number of bytes that the worker measured.
func TestReportSizes(t *testing.T) {
	t.Parallel()

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	client, bodies := reportBodies(t)

	rapid.Check(t, func(trial *rapid.T) {
		report := drawReport(trial)

		err := sendReport(context.Background(), client, report)
		if err != nil {
			trial.Fatal(err)
		}

		got, invalid := wirecheck.Decode[serverv1.WorkerReport](checker, "WorkerReport", <-bodies)
		if invalid != nil {
			trial.Fatal(invalid)
		}

		overhead, parse := worker.ParseBytes(got.WorkloadOverhead.Memory)
		if parse != nil || overhead != report.OverheadMemoryBytes ||
			wireSize(trial, got.Capacity) != report.Capacity ||
			wireSize(trial, got.Allocatable) != report.Allocatable {
			trial.Fatalf("sent %+v, arrived %+v", report, got)
		}
	})
}

// sendReport sends a report, and drops what the answer says.
func sendReport(ctx context.Context, client *Client, report worker.Report) error {
	_, err := client.Report(ctx, report)

	return err
}

// Each start of a report arrives with its reservation, phase and time, and the
// control number of the answer comes back.
func TestReportStarts(t *testing.T) {
	t.Parallel()

	const startID = "workload_start_01kc000000e008000000000001"

	var report worker.Report

	report.ID, report.Name, report.Version = workerID, workerName, "v1"
	report.Run, report.Sequence, report.Complete = 1, 1, true
	report.OS, report.Architecture = "linux", "amd64"
	report.Control = new(int64(4))
	report.Starts = []worker.StartReport{
		{
			ID: startID, Reservation: 2, Phase: worker.Preparing, StartedAt: time.Time{},
			Progress: new(int64(5)),
		},
		{
			ID: startID, Reservation: 3, Phase: worker.Ending,
			StartedAt: time.Date(2026, 12, 29, 1, 2, 3, 4, time.UTC),
			Progress:  nil,
		},
	}

	answer, got := sendOnce(t, report, `{"control":7}`)

	if answer.Control != 7 || got.Starts == nil || got.Control == nil || *got.Control != 4 ||
		got.Complete == nil || !*got.Complete {
		t.Fatalf("answer %+v, sent %+v", answer, got)
	}

	checkStarts(t, *got.Starts, startID)
	checkProgress(t, *got.Starts)
}

// checkProgress wants the number of the preparing entry, and none of the other.
func checkProgress(t *testing.T, sent []serverv1.WorkerReportStart) {
	t.Helper()

	if sent[0].Progress == nil || *sent[0].Progress != 5 || sent[1].Progress != nil {
		t.Errorf("progress in %+v", sent)
	}
}

// checkStarts wants the two entries of TestReportStarts.
func checkStarts(t *testing.T, sent []serverv1.WorkerReportStart, startID string) {
	t.Helper()

	if len(sent) != 2 || sent[0].Id != startID || sent[0].Reservation != 2 ||
		sent[0].Phase != "preparing" || sent[0].StartedAt != nil {
		t.Fatalf("starts %+v", sent)
	}

	if sent[1].Phase != "ending" || sent[1].StartedAt == nil ||
		*sent[1].StartedAt != "2026-12-29T01:02:03.000000004Z" {
		t.Errorf("the second start %+v", sent[1])
	}
}

// sendOnce sends one report to a server that answers with answer, and returns
// what the answer says and what arrived.
func sendOnce(
	t *testing.T, report worker.Report, answer string,
) (worker.Answer, serverv1.WorkerReport) {
	t.Helper()

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	client, bodies := answeringLink(t, answer)

	got, err := client.Report(t.Context(), report)
	requireOK(t, err)

	sent, err := wirecheck.Decode[serverv1.WorkerReport](checker, "WorkerReport", <-bodies)
	requireOK(t, err)

	return got, sent
}

// answeringLink is a client of a server that gives each request this answer. It
// also returns what the requests had.
func answeringLink(t *testing.T, answer string) (*Client, <-chan []byte) {
	t.Helper()

	bodies := make(chan []byte, 1)
	listener := listen(t)
	client := NewLink(func() (string, error) { return listener.Addr().String(), nil })

	var server http.Server

	server.Protocols = client.protocols
	server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		bodies <- raw

		_, _ = io.WriteString(writer, answer)
	})

	go func() { _ = server.Serve(listener) }()

	return client, bodies
}

// An outcome and an end arrive with their claim and result, and only a final
// refusal of the server is one for the worker.
func TestStartMessages(t *testing.T) {
	t.Parallel()

	const startID = "workload_start_01kc000000e008000000000001"

	var (
		outcome worker.OutcomeReport
		end     worker.EndReport
	)

	outcome.StartID, outcome.WorkerID, outcome.Run, outcome.Reservation = startID, workerID, 2, 3
	outcome.Result.ExitCode = new(3)
	outcome.Result.StartedAt = time.Date(2026, 12, 29, 1, 2, 3, 0, time.UTC)
	outcome.Result.Stdout.Missing, outcome.Result.Stderr.Size = true, 5
	end.Claim, end.CreationMarker = outcome.Claim, true
	end.Result.Reason = worker.LostReason

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	client, bodies := answeringLink(t, `{}`)
	requireOK(t, client.Outcome(t.Context(), outcome))

	sent, err := wirecheck.Decode[serverv1.StartOutcomeReport](
		checker, "StartOutcomeReport", <-bodies,
	)
	requireOK(t, err)

	result := sent.Result
	if sent.Id != workerID || sent.Run != 2 || sent.Reservation != 3 || *result.ExitCode != 3 ||
		*result.StartedAt != "2026-12-29T01:02:03Z" || result.FinishedAt != nil ||
		result.Reason != nil || !result.Stdout.Missing || result.Stderr.Size != 5 {
		t.Errorf("outcome %+v", sent)
	}

	checkEndMessage(t, client, bodies, checker, end)
}

// checkEndMessage wants the end of TestStartMessages on the wire.
func checkEndMessage(
	t *testing.T, client *Client, bodies <-chan []byte, checker *wirecheck.Checker,
	end worker.EndReport,
) {
	t.Helper()

	requireOK(t, client.End(t.Context(), end))

	ended, err := wirecheck.Decode[serverv1.StartEndReport](checker, "StartEndReport", <-bodies)
	requireOK(t, err)

	if !ended.CreationMarker || *ended.Result.Reason != worker.LostReason ||
		ended.Result.ExitCode != nil || ended.Result.StartedAt != nil {
		t.Errorf("end %+v", ended)
	}
}

func TestStartRefusals(t *testing.T) {
	t.Parallel()

	for code, test := range map[string]struct {
		status int
		final  bool
	}{
		"not-found":            {404, true},
		"end-not-accepted":     {409, true},
		"outcome-not-accepted": {409, true},
		"invalid-request":      {400, false},
		databaseDown:           {503, false},
		"server-draining":      {503, false},
	} {
		stand := &standIn{[]response{{test.status, "", `{"code":"` + code + `"}`}}, nil}

		var end worker.EndReport

		err := stand.serve(t).End(t.Context(), end)

		refusal, final := errors.AsType[worker.RefusalError](err)
		if err == nil || final != test.final || final && refusal.Answer != code {
			t.Errorf("%s: %v", code, err)
		}
	}
}

// Each stop of an answer arrives with its reservation and grace period.
func TestReportAnswerStops(t *testing.T) {
	t.Parallel()

	var report worker.Report

	report.ID, report.Name, report.Version = workerID, workerName, "v1"
	report.Run, report.Sequence, report.OS, report.Architecture = 1, 1, "plan9", "riscv64"

	const startID = "workload_start_01kc000000e008000000000001"

	answer, _ := sendOnce(t, report, `{"control":7,"stops":[{"start":"`+startID+`",
		"reservation":2,"reason":"user-request","terminationGrace":"30s","unknown":false}],
		"reservations":[{"start":"`+startID+`","reservation":3}]}`)

	want := []worker.Stop{{
		StartID: startID, Reservation: 2, Number: 0, Reason: worker.RequestedStop,
		Grace: 30 * time.Second, Unknown: false,
	}}
	offers := []worker.Offer{{StartID: startID, Reservation: 3}}

	if !slices.Equal(answer.Stops, want) || !slices.Equal(answer.Reserved, offers) {
		t.Errorf("answer %+v", answer)
	}
}
