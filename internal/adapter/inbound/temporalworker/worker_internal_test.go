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
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

const (
	testWorker, caseWaitFail = "alpha", "wait-fail"
	caseDialFail, fullSeq    = "dial-fail", "wait checksum dial wf act start serve stop close"
)

var (
	errFakeWait, errFakeDial   = errors.New("wait failed"), errors.New("dial failed")
	errFakeStart, errFakeFatal = errors.New("start failed"), errors.New("fatal temporal error")
	errFakeServe, errFakeLate  = errors.New("serve failed"), errors.New("fatal while stopping")
)

type fakePoller struct {
	client.Client

	events   chan<- string
	startErr error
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

	return w.startErr
}

type stopCase struct {
	name, events string
	err          error
}

func stopCases() []stopCase {
	return []stopCase{
		{caseWaitFail, "wait", errFakeWait},
		{caseDialFail, "wait checksum dial", errFakeDial},
		{"start-fail", "wait checksum dial wf act start close", errFakeStart},
		{"idle-cancel", fullSeq, nil},
		{"active-cancel", fullSeq, nil},
		{"fatal-sdk", fullSeq, errFakeFatal},
		{"serve-fail", fullSeq, errFakeServe},
	}
}

type stopProbe struct {
	events     chan string
	gotOpts    worker.Options
	queue, sum string
	waitErr    error
	dial       client.Options
	poller     *fakePoller
}

// Wait stands in for the slot. Only the first wait happens, because no launch ends.
func (p *stopProbe) Wait(_ context.Context, log func(string, ...any), name string) error {
	p.events <- "wait"

	log("waited", "for", name)

	return p.waitErr
}

func (p *stopProbe) sdk(name string) sdk {
	return sdk{
		checksum: func(sum string) { p.sum = sum; p.events <- "checksum" },
		dial: func(_ context.Context, opts client.Options) (client.Client, error) {
			p.dial = opts
			p.events <- "dial"

			if opts.Logger != nil {
				opts.Logger.Info("dialed")
			}

			p.poller = &fakePoller{
				Client: nil, events: p.events, startErr: nil, wf: nil, act: nil, onFatal: nil,
			}

			if name == caseDialFail {
				return nil, errFakeDial
			}

			return p.poller, nil
		},
		newPoller: func(_ client.Client, queue string, opts worker.Options) poller {
			p.queue, p.gotOpts = queue, opts
			p.poller.onFatal = opts.OnFatalError

			if name == "start-fail" {
				p.poller.startErr = errFakeStart
			}

			return p.poller
		},
	}
}

func (p *stopProbe) serve(
	ctx, serveCtx context.Context, name string, cancel context.CancelFunc,
) error {
	p.events <- "serve"

	switch name {
	case "serve-fail":
		return errFakeServe
	case "fatal-sdk":
		p.gotOpts.OnFatalError(errFakeFatal)
	case "active-cancel":
		harness, _ := p.poller.act.(*activities.AgentHarness)
		launch := agent.Launch{
			LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: testWorker,
			Harness: "claude", LLMProfile: "claude-code:primary",
			ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "hi", TimeLimitSeconds: 60,
		}

		go cancel()

		_, _ = harness.RunHarness(ctx, launch) // It returns only once canceled.
	default:
		cancel()
	}

	<-serveCtx.Done()

	return nil
}

// Safety and liveness: polling starts before readiness, the worker stops before
// the client closes, and every failure mode returns without leaking the client. An error
// while the worker stops doesn't become its result.
func TestWorkerStop(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		scenario := rapid.SampledFrom(stopCases()).Draw(trial, "case")
		ver := rapid.SampledFrom([]string{"", "v1.2.3"}).Draw(trial, "version")

		var probe stopProbe

		probe.events = make(chan string, 16)
		if scenario.name == caseWaitFail {
			probe.waitErr = errFakeWait
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var first, later bytes.Buffer

		opts := Options{
			Name:      testWorker,
			Version:   ver,
			Address:   "127.0.0.1:7233",
			Namespace: "ns",
			Slot:      &probe,
			Harness: &activities.AgentHarness{
				Worker: testWorker, Run: untilCanceled, Beat: 0,
			},
			Log: slog.New(slog.NewTextHandler(&later, nil)),
		}
		serve := func(serveCtx context.Context) error {
			return probe.serve(ctx, serveCtx, scenario.name, cancel)
		}

		err := run(
			ctx,
			slog.New(slog.NewTextHandler(&first, nil)),
			opts,
			serve,
			probe.sdk(scenario.name),
		)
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

		assertLogs(trial, first.String(), later.String(), got)
		assertPollerState(trial, scenario.name, ver, &probe)
	})
}

// assertLogs wants only the first wait in the first log. The later one gets the lines of
// Temporal's library and the queue.
func assertLogs(trial *rapid.T, first, later string, events []string) {
	if strings.Count(first, "\n") != 1 || !strings.Contains(first, "waited for=alpha") ||
		strings.Contains(later, "waited") ||
		strings.Contains(later, "msg=dialed") != slices.Contains(events, "dial") ||
		strings.Contains(later, "task_queue=agents/alpha") != slices.Contains(events, "serve") {
		trial.Fatalf("first log %q, later log %q", first, later)
	}
}

// untilCanceled is a launch that has no workload to look up.
func untilCanceled(ctx context.Context, _ agent.Launch) agent.Result {
	<-ctx.Done()

	var result agent.Result

	return result
}

func assertPollerState(trial *rapid.T, name, ver string, probe *stopProbe) {
	if name == caseWaitFail {
		return
	}

	if probe.sum != cmp.Or(ver, "dev") || probe.dial.HostPort != "127.0.0.1:7233" ||
		probe.dial.Namespace != "ns" {
		trial.Fatalf("%s: sum=%q dial=%+v", name, probe.sum, probe.dial)
	}

	if name != caseDialFail {
		assertPollerRegistered(trial, name, probe)
	}
}

func assertPollerRegistered(trial *rapid.T, name string, probe *stopProbe) {
	harness, isHarness := probe.poller.act.(*activities.AgentHarness)
	wfMatch := reflect.ValueOf(probe.poller.wf).Pointer() ==
		reflect.ValueOf(workflow.AgentLauncher).Pointer()
	actSlots := probe.gotOpts.Tuner.GetActivityTaskSlotSupplier()

	if probe.queue != "agents/alpha" ||
		probe.gotOpts.MaxHeartbeatThrottleInterval != 10*time.Second ||
		!probe.gotOpts.DisableEagerActivities ||
		actSlots.MaxSlots() != 1 || actSlots.TryReserveSlot(nil) != nil ||
		!wfMatch || !isHarness || harness.Worker != testWorker {
		trial.Fatalf("%s: queue=%q throttle=%v", name, probe.queue,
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

		var (
			probe stopProbe
			lines bytes.Buffer
		)

		probe.events = make(chan string, 16)
		probe.waitErr = errors.Join(workload.ErrWorkerNoLaunches)

		var opts Options

		opts.Name, opts.Slot = testWorker, &probe
		opts.Log = slog.New(slog.NewTextHandler(&lines, nil))
		served := 0
		err := run(t.Context(), slog.New(slog.DiscardHandler), opts,
			func(context.Context) error {
				served++

				return want
			}, probe.sdk(""))

		close(probe.events)

		var events []string
		for event := range probe.events {
			events = append(events, event)
		}

		text := lines.String()
		// The message starts as it does on a worker that takes launches.
		prefixed := want == nil || strings.HasPrefix(fmt.Sprint(err), "worker: ")
		if !errors.Is(err, want) || !prefixed || served != 1 ||
			!slices.Equal(events, []string{"wait"}) ||
			strings.Count(text, "\n") != 1 ||
			!strings.Contains(text, "level=WARN") {
			trial.Fatalf("%v after %d calls and %v: %s", err, served, events, text)
		}
	})
}
