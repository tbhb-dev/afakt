// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmupstream_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const providerLimit = 4*time.Minute + 45*time.Second

type modelTest interface {
	rapid.TB
	Context() context.Context
}

type preparedModel struct {
	io.Reader

	delay time.Duration
}

func (m *preparedModel) Read(data []byte) (int, error) {
	time.Sleep(m.delay)
	m.delay = 0

	return m.Reader.Read(data) //nolint:wrapcheck // A reader's errors pass unchanged.
}

type modelTrial struct {
	gateway *llmgateway.Forwarder
	logs    bytes.Buffer
	reports []faults.Report
}

func (m *modelTrial) Report(_ context.Context, report faults.Report) {
	m.reports = append(m.reports, report)
}

func newModelTrial(upstream llmupstream.Options) *modelTrial {
	trial := new(modelTrial)
	log := slog.New(slog.NewTextHandler(&trial.logs, nil))
	client := llmupstream.New(upstream)
	trial.gateway = llmgateway.NewForwarder(client, log, llmgateway.Timeout(trial, time.Now))

	return trial
}

//nolint:nonamedreturns // Recovery records whether the HTTP handler aborted.
func (m *modelTrial) ask(
	ctx context.Context, answer *httptest.ResponseRecorder, prepare time.Duration,
) (cut bool) {
	defer func() {
		if failure := recover(); failure != nil {
			//nolint:err113,errorlint // The HTTP handler panics with the bare sentinel.
			cut = failure == http.ErrAbortHandler
			if !cut {
				panic(failure)
			}
		}
	}()

	message := &preparedModel{strings.NewReader(modelMessage), prepare}
	m.gateway.Forward(ctx, answer, message, secretValue, binding("deadline"))

	return false
}

type watchedModelConn struct {
	net.Conn

	closed func()
}

func (c watchedModelConn) Close() error {
	err := c.Conn.Close()
	c.closed()

	return err //nolint:wrapcheck // A connection's errors pass unchanged.
}

func providerPipe(config *tls.Config, serve func(*tls.Conn)) net.Conn {
	near, far := net.Pipe()

	go func() {
		defer func() { _ = far.Close() }()

		serve(tls.Server(far, config))
	}()

	return near
}

func drainModel(conn *tls.Conn) bool {
	request, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return false
	}

	_, err = io.Copy(io.Discard, request.Body)

	return errors.Join(err, request.Body.Close()) == nil
}

func silentModel(ctx context.Context, conn *tls.Conn, state string, closed <-chan struct{}) {
	switch state {
	case "handshake":
	case "write":
		_ = conn.HandshakeContext(ctx)
	default:
		if !drainModel(conn) {
			return
		}

		if state == "partial head" {
			_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nX-Provider: "+hostile+"\r\n")
		}
	}

	<-closed
}

func (m *modelTrial) checkTimeout(
	test rapid.TB, answer *httptest.ResponseRecorder, cut bool, detected time.Time,
) {
	test.Helper()

	const body = `{"type":"error","error":{"type":"api_error","message":"afakt LLM gateway: upstream-timeout: ` +
		`the model provider didn't start its answer in time"}}`

	head := answer.Header()

	code := head.Get("Afakt-Llm-Gateway-Error")
	if answer.Code != http.StatusGatewayTimeout || answer.Body.String() != body+"\n" ||
		code != "upstream-timeout" || head.Get("Content-Type") != "application/json" ||
		head.Get("X-Should-Retry")+head.Get("Retry-After") != "" {
		test.Errorf("answer %d %v %q", answer.Code, head, answer.Body)
	}

	if !strings.Contains(m.logs.String(), "status=504 reason=upstream-timeout outcome=refused") {
		test.Errorf("request log: %s", &m.logs)
	}

	want := faults.Report{
		Fault: faults.ProviderUnreachable, Subject: "model provider", State: faults.Unresolved,
		Since: detected, Tries: 1, Source: "llmgateway.forward",
		LastError: "no response head within the time limit",
	}
	if cut || len(m.reports) != 1 || m.reports[0] != want {
		test.Errorf("cut %v, reports %v, want %v", cut, m.reports, want)
	}
}

func (m *modelTrial) checkNext(test modelTest) {
	test.Helper()

	answer, count := httptest.NewRecorder(), len(m.reports)

	cut := m.ask(test.Context(), answer, 0)
	if cut || answer.Code != http.StatusOK || answer.Body.String() != "ok" ||
		len(m.reports) != count {
		test.Errorf("next answer %d %q, reports %v", answer.Code, answer.Body, m.reports)
	}
}

// checkSilentProvider also sends a later request through the same forwarder.
func checkSilentProvider(test modelTest, prepare, leave time.Duration, state string) {
	test.Helper()

	const recovery = "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok"

	config, roots := llmupstreamtest.Certify(test, providerName)

	dials, closed := 0, make(chan struct{})
	peerCtx := test.Context()
	silence := func(peer *tls.Conn) { silentModel(peerCtx, peer, state, closed) }
	dial := func(context.Context, string, string) (net.Conn, error) {
		dials++
		if dials == 1 {
			conn := providerPipe(config, silence)

			return watchedModelConn{conn, sync.OnceFunc(func() { close(closed) })}, nil
		}

		return providerPipe(config, func(peer *tls.Conn) {
			if drainModel(peer) {
				_, _ = io.WriteString(peer, recovery)
			}
		}), nil
	}
	trial := newModelTrial(llmupstream.Options{Dial: dial, Roots: roots})

	ctx, cancel := context.WithTimeout(test.Context(), leave)
	defer cancel()

	answer, start := httptest.NewRecorder(), time.Now()

	cut := trial.ask(ctx, answer, prepare)
	if took := time.Since(start); took != min(leave, providerLimit) || dials != 1 {
		test.Fatalf("%s after %v of preparation: took %v, dials %d", state, prepare, took, dials)
	}

	if leave > providerLimit {
		trial.checkTimeout(test, answer, cut, start.Add(providerLimit))
	} else if !cut || len(trial.reports) != 0 {
		test.Errorf("caller left: cut %v, reports %v", cut, trial.reports)
	}

	select {
	case <-closed:
	case <-time.After(time.Second):
		test.Fatal("the provider connection stayed open")
	}

	trial.checkNext(test)
}

func TestSilentProvider(t *testing.T) {
	t.Parallel()

	states := []string{"handshake", "write", "no head", "partial head"}
	for _, state := range states {
		t.Run(state, func(t *testing.T) {
			t.Parallel()

			for _, leave := range []time.Duration{3 * time.Minute, 5 * time.Minute} {
				synctest.Test(
					t,
					func(t *testing.T) { checkSilentProvider(t, 2*time.Minute, leave, state) },
				)
			}
		})
	}

	rapid.Check(t, func(run *rapid.T) {
		prepare := rapid.IntRange(0, 120).Draw(run, "prepare")
		leave := rapid.OneOf(rapid.IntRange(prepare+1, 284), rapid.IntRange(286, 300)).
			Draw(run, "caller deadline")
		state := rapid.SampledFrom(states).Draw(run, "blocked phase")
		prep, limit := time.Duration(prepare)*time.Second, time.Duration(leave)*time.Second

		rapid.SyncTest(run, func(run *rapid.T) {
			checkSilentProvider(run, prep, limit, state)
		})
	})
}

func slowModel(peer *tls.Conn, delay int, gaps []int) {
	if !drainModel(peer) {
		return
	}

	time.Sleep(time.Duration(delay) * time.Second)

	_, _ = io.WriteString(peer, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n1\r\nx\r\n")

	if len(gaps) == 0 {
		_, _ = peer.Read(make([]byte, 1))

		return
	}

	for _, gap := range gaps {
		time.Sleep(time.Duration(gap) * time.Second)

		_, _ = io.WriteString(peer, "1\r\nx\r\n")
	}

	_, _ = io.WriteString(peer, "0\r\n\r\n")
}

func checkSlowAnswer(test modelTest, prepare, head int, gaps []int) {
	test.Helper()

	config, roots := llmupstreamtest.Certify(test, providerName)
	dial := func(context.Context, string, string) (net.Conn, error) {
		return providerPipe(
			config,
			func(peer *tls.Conn) { slowModel(peer, head-prepare, gaps) },
		), nil
	}

	trial := newModelTrial(llmupstream.Options{Dial: dial, Roots: roots})
	answer, start := httptest.NewRecorder(), time.Now()
	cut := trial.ask(test.Context(), answer, time.Duration(prepare)*time.Second)

	want, elapsed, outcome := strings.Repeat("x", 1+len(gaps)), head, "ok"
	for _, gap := range gaps {
		elapsed += gap
	}

	stalls := len(gaps) == 0
	if stalls {
		want, elapsed, outcome = "x", head+300, "cut-upstream"
	}

	if took := time.Since(start); cut != stalls || took != time.Duration(elapsed)*time.Second ||
		answer.Code != http.StatusOK || answer.Body.String() != want || len(trial.reports) != 0 ||
		!strings.Contains(trial.logs.String(), "outcome="+outcome) {
		test.Errorf("answer %d %q after %v, cut %v, reports %v, log %s",
			answer.Code, answer.Body, took, cut, trial.reports, &trial.logs)
	}
}

func TestSlowAnswers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) { checkSlowAnswer(t, 120, 284, []int{299}) })
	synctest.Test(t, func(t *testing.T) { checkSlowAnswer(t, 20, 20, nil) })

	rapid.Check(t, func(r *rapid.T) {
		prepare := rapid.IntRange(0, 120).Draw(r, "prepare")
		head := rapid.IntRange(prepare, 284).Draw(r, "head")
		gaps := rapid.SliceOfN(rapid.IntRange(0, 299), 1, 5).Draw(r, "gaps")
		rapid.SyncTest(r, func(r *rapid.T) { checkSlowAnswer(r, prepare, head, gaps) })
	})
}

func checkEarlyReply(t *testing.T, prepare, elapsed time.Duration, dials, status int, code string) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		dial := func(context.Context, string, string) (net.Conn, error) {
			attempts++

			time.Sleep(10 * time.Second)

			return nil, os.ErrDeadlineExceeded
		}
		trial := newModelTrial(llmupstream.Options{Dial: dial, Roots: nil})

		for attempt := 1; attempt <= 2; attempt++ {
			answer, start := httptest.NewRecorder(), time.Now()
			cut := trial.ask(t.Context(), answer, prepare)
			head := answer.Header()

			if took := time.Since(start); cut || took != elapsed || answer.Code != status ||
				head.Get(
					"Afakt-Llm-Gateway-Error",
				) != code || len(trial.reports) != 0 || attempts != dials*attempt {
				t.Errorf("answer %d %v after %v, dials %d, reports %v",
					answer.Code, head, took, attempts, trial.reports)
			}
		}
	})
}

func TestNoTimeLeft(t *testing.T) {
	t.Parallel()

	for _, prepare := range []time.Duration{providerLimit, providerLimit + time.Second} {
		checkEarlyReply(t, prepare, prepare, 0, http.StatusRequestTimeout, "request-timeout")
	}
}

func TestFailedDials(t *testing.T) {
	t.Parallel()

	checkEarlyReply(t, 0, 10*time.Second, 1, http.StatusBadGateway, "upstream-unreachable")
}
