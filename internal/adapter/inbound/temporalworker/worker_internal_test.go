// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalworker

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	caseOpenFail, caseDialFail = "open-fail", "dial-fail"
	caseCancel, caseFatal      = "cancel", "fatal-sdk"
	caseServeFail              = "serve-fail"
	// The events of a worker that polled, from its start to its end.
	fullSeq = "open checksum wait dial wf act start stop close"
)

var (
	errFakeOpen, errFakeDial   = errors.New("open failed"), errors.New("dial failed")
	errFakeStart, errFakeFatal = errors.New("start failed"), errors.New("fatal temporal error")
	errFakeServe, errFakeLate  = errors.New("serve failed"), errors.New("fatal while stopping")
)

type fakePoller struct {
	client.Client

	events   chan<- string
	startErr error
	started  chan struct{}
	wf, act  any
	onFatal  func(error)
}

func (w *fakePoller) Close()                  { w.events <- "close" }
func (w *fakePoller) RegisterWorkflow(wf any) { w.wf = wf; w.events <- "wf" }
func (w *fakePoller) RegisterActivity(a any)  { w.act = a; w.events <- "act" }

// Stop also reports an error, which comes too late to be the worker's result.
func (w *fakePoller) Stop() { w.events <- "stop"; w.onFatal(errFakeLate) }

func (w *fakePoller) Start() error {
	w.events <- "start"

	if w.startErr == nil {
		close(w.started)
	}

	return w.startErr
}

// testWork stands in for what a caller of the poller registers.
func testWork() Work {
	return Work{Queue: "agents/alpha", Register: func(registry Registry) {
		registry.RegisterWorkflow("workflow")
		registry.RegisterActivity("activity")
	}}
}

type stopCase struct {
	name, events string
	err          error
}

func stopCases() []stopCase {
	return []stopCase{
		{caseOpenFail, "open", errFakeOpen},
		{"held-cancel", "open checksum wait", nil},
		{"held-serve-fail", "open checksum wait", errFakeServe},
		{caseDialFail, "open checksum wait dial", errFakeDial},
		{"start-fail", "open checksum wait dial wf act start close", errFakeStart},
		{caseCancel, fullSeq, nil},
		{caseFatal, fullSeq, errFakeFatal},
		{caseServeFail, fullSeq, errFakeServe},
	}
}

// stopProbe stands in for the gate and for Temporal's library.
type stopProbe struct {
	Gate

	events     chan string
	name       string
	gotOpts    worker.Options
	queue, sum string
	openErr    error
	waiting    chan struct{} // Closes once the worker waits for the slot.
	waited     func()
	dial       client.Options
	poller     *fakePoller
}

func newProbe(name string) *stopProbe {
	var probe stopProbe

	probe.events, probe.name = make(chan string, 16), name
	probe.waiting = make(chan struct{})
	probe.waited = sync.OnceFunc(func() { close(probe.waiting) })
	probe.poller = new(fakePoller)
	probe.poller.events, probe.poller.started = probe.events, make(chan struct{})

	return &probe
}

func (p *stopProbe) Open(context.Context) error {
	p.events <- "open"

	return p.openErr
}

// Wait finds the slot held until the worker stops, in the cases that are about that.
func (p *stopProbe) Wait(ctx context.Context) error {
	p.events <- "wait"

	p.waited()

	if strings.HasPrefix(p.name, "held") {
		<-ctx.Done()

		return errors.Join(ctx.Err())
	}

	return nil
}

func (p *stopProbe) sdk() sdk {
	return sdk{
		checksum: func(sum string) { p.sum = sum; p.events <- "checksum" },
		dial: func(_ context.Context, opts client.Options) (client.Client, error) {
			p.dial = opts
			p.events <- "dial"

			if opts.Logger != nil {
				opts.Logger.Info("dialed")
			}

			if p.name == caseDialFail {
				return nil, errFakeDial
			}

			return p.poller, nil
		},
		newPoller: func(_ client.Client, queue string, opts worker.Options) poller {
			p.queue, p.gotOpts = queue, opts
			p.poller.onFatal = opts.OnFatalError

			if p.name == "start-fail" {
				p.poller.startErr = errFakeStart
			}

			return p.poller
		},
	}
}

// serve is the health check and the reports, which run beside the wait and the poller.
func (p *stopProbe) serve(serveCtx context.Context, cancel context.CancelFunc) error {
	switch p.name {
	case "held-cancel":
		<-p.waiting
		cancel()
	case "held-serve-fail":
		<-p.waiting

		return errFakeServe
	case caseCancel, caseFatal, caseServeFail:
		<-p.poller.started
	}

	switch p.name {
	case caseServeFail:
		return errFakeServe
	case caseFatal:
		p.gotOpts.OnFatalError(errFakeFatal)
	case caseCancel:
		cancel()
	}

	<-serveCtx.Done() // A failed dial or start ends it too.

	return nil
}

// Safety and liveness: serve runs while the worker waits for its slot, a stop ends that
// wait at once, polling starts only after it, the worker stops before the client closes,
// and every failure mode returns without leaking the client. An error while the worker
// stops doesn't become its result.
func TestWorkerStop(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		scenario := rapid.SampledFrom(stopCases()).Draw(trial, "case")
		ver := rapid.SampledFrom([]string{"", "v1.2.3"}).Draw(trial, "version")

		probe := newProbe(scenario.name)
		if scenario.name == caseOpenFail {
			probe.openErr = errFakeOpen
		}

		// Without the deadline, a wait that keeps serve from running would hang this test.
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		var lines bytes.Buffer

		opts := Options{
			Name: "alpha", Version: ver, Address: "127.0.0.1:7233", Namespace: "ns",
			Gate: probe, Work: testWork(), Log: slog.New(slog.NewTextHandler(&lines, nil)),
		}

		err := run(ctx, opts, func(serveCtx context.Context) error {
			return probe.serve(serveCtx, cancel)
		}, probe.sdk())
		close(probe.events)

		var got []string
		for ev := range probe.events {
			got = append(got, ev)
		}

		want := strings.Fields(scenario.events)
		if !errors.Is(err, scenario.err) || !slices.Equal(got, want) {
			trial.Fatalf("%s: err=%v (want %v), events=%v (want %v)",
				scenario.name, err, scenario.err, got, want)
		}

		assertLog(trial, lines.String(), got)
		assertPollerState(trial, ver, probe)
	})
}

// assertLog wants the lines of Temporal's library, and the queue once it polls.
func assertLog(trial *rapid.T, lines string, events []string) {
	if strings.Contains(lines, "msg=dialed") != slices.Contains(events, "dial") ||
		strings.Contains(lines, "task_queue=agents/alpha") != slices.Contains(events, "stop") {
		trial.Fatalf("log %q after %v", lines, events)
	}
}

func assertPollerState(trial *rapid.T, ver string, probe *stopProbe) {
	if probe.name == caseOpenFail {
		return
	}

	if probe.sum != cmp.Or(ver, "dev") {
		trial.Fatalf("%s: sum=%q", probe.name, probe.sum)
	}

	if probe.name != caseDialFail && !strings.HasPrefix(probe.name, "held") {
		assertPollerRegistered(trial, probe)
	}
}

func assertPollerRegistered(trial *rapid.T, probe *stopProbe) {
	actSlots := probe.gotOpts.Tuner.GetActivityTaskSlotSupplier()

	if probe.dial.HostPort != "127.0.0.1:7233" || probe.dial.Namespace != "ns" ||
		probe.queue != "agents/alpha" ||
		probe.gotOpts.MaxHeartbeatThrottleInterval != 10*time.Second ||
		!probe.gotOpts.DisableEagerActivities ||
		actSlots.MaxSlots() != 1 || actSlots.TryReserveSlot(nil) != nil ||
		probe.poller.wf != "workflow" || probe.poller.act != "activity" {
		trial.Fatalf("%s: queue=%q throttle=%v", probe.name, probe.queue,
			probe.gotOpts.MaxHeartbeatThrottleInterval)
	}
}

// Safety and liveness: a worker that takes no launches serves until serve
// returns, with what serve returns, and never reaches Temporal.
func TestNoLaunches(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		var want error
		if rapid.Bool().Draw(trial, "serve fails") {
			want = errFakeServe
		}

		var lines bytes.Buffer

		probe := newProbe("")
		probe.openErr = errors.Join(workload.ErrWorkerNoLaunches)

		var opts Options

		opts.Name, opts.Gate = "alpha", probe
		opts.Log = slog.New(slog.NewTextHandler(&lines, nil))
		served := 0
		err := run(t.Context(), opts,
			func(context.Context) error {
				served++

				return want
			}, probe.sdk())

		close(probe.events)

		var events []string
		for event := range probe.events {
			events = append(events, event)
		}

		text := lines.String()
		// The message starts as it does on a worker that takes launches.
		prefixed := want == nil || strings.HasPrefix(fmt.Sprint(err), "worker: ")
		if !errors.Is(err, want) || !prefixed || served != 1 ||
			!slices.Equal(events, []string{"open"}) ||
			strings.Count(text, "\n") != 1 ||
			!strings.Contains(text, "level=WARN") {
			trial.Fatalf("%v after %d calls and %v: %s", err, served, events, text)
		}
	})
}
