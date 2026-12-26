// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker //nolint:testpackage // Exercise shutdown ordering through workerDeps.

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

const (
	testWorker, caseUnnamed = "alpha", "unnamed"
	caseDialFail, fullSeq   = "dial-fail", "checksum dial wf act start serve stop close"
	modeCancel, modeFail    = "cancel", "fail"
)

var (
	errFakeDial                = errors.New("dial failed")
	errFakeStart, errFakeFatal = errors.New("start failed"), errors.New("fatal temporal error")
	errFakeServe, errSlotStuck = errors.New("serve failed"), errors.New("slot stuck")
)

type fakePoller struct {
	client.Client

	events   chan<- string
	startErr error
	wf, act  any
}

func (w *fakePoller) Close()                  { w.events <- "close" }
func (w *fakePoller) RegisterWorkflow(wf any) { w.wf = wf; w.events <- "wf" }
func (w *fakePoller) RegisterActivity(a any)  { w.act = a; w.events <- "act" }
func (w *fakePoller) Stop()                   { w.events <- "stop" }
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
		{caseUnnamed, "serve", nil},
		{caseDialFail, "checksum dial", errFakeDial},
		{"start-fail", "checksum dial wf act start close", errFakeStart},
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
	dial       client.Options
	poller     *fakePoller
}

func (p *stopProbe) deps(ctx context.Context, name string, cancel context.CancelFunc) workerDeps {
	return workerDeps{
		checksum: func(sum string) { p.sum = sum; p.events <- "checksum" },
		dial: func(_ context.Context, opts client.Options) (client.Client, error) {
			p.dial = opts
			p.events <- "dial"

			p.poller = &fakePoller{Client: nil, events: p.events, startErr: nil, wf: nil, act: nil}

			if name == caseDialFail {
				return nil, errFakeDial
			}

			return p.poller, nil
		},
		newWorker: func(_ client.Client, queue string, opts worker.Options) agentWorker {
			p.queue, p.gotOpts = queue, opts

			if name == "start-fail" {
				p.poller.startErr = errFakeStart
			}

			return p.poller
		},
		serve: func(serveCtx context.Context, _ *slog.Logger, _ uint16) error {
			return p.serve(ctx, serveCtx, name, cancel)
		},
		runner: func(
			rc context.Context, _ workload.LocalOptions, _ []string, _, _ io.Writer,
		) (string, int, error) {
			<-rc.Done()

			return "", -1, rc.Err()
		},
		view: nil, // The runner returns no workload ID to look up.
		wait: func(context.Context, func(string, ...any), string) error { return nil },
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
		launch := workload.AgentLaunch{
			LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: testWorker,
			Harness: "claude", LLMProfile: "claude-code:primary",
			ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "hi",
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
// the client closes, and every failure mode returns without leaking the client.
func TestWorkerStop(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		scenario := rapid.SampledFrom(stopCases()).Draw(trial, "case")
		ver := rapid.SampledFrom([]string{"", "v1.2.3"}).Draw(trial, "version")

		var cfg config.Config

		var probe stopProbe

		probe.events = make(chan string, 16)
		cfg.Version, cfg.TemporalAddress, cfg.TemporalNamespace = ver, "127.0.0.1:7233", "ns"

		if scenario.name != caseUnnamed {
			cfg.WorkerName = testWorker
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		err := run(ctx, slog.New(slog.DiscardHandler), cfg, probe.deps(ctx, scenario.name, cancel))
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

		assertPollerState(trial, scenario.name, ver, &probe)
	})

	var cfg config.Config

	cfg.WorkerName, cfg.TemporalAddress, cfg.TemporalNamespace = testWorker, "127.0.0.1:0", "ns"
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if Run(ctx, slog.New(slog.DiscardHandler), cfg) == nil {
		t.Fatal("canceled Run returned nil")
	}
}

func assertPollerState(trial *rapid.T, name, ver string, probe *stopProbe) {
	if name == caseUnnamed {
		return
	}

	if probe.sum != cmp.Or(ver, "dev") || probe.dial.HostPort != "127.0.0.1:7233" ||
		probe.dial.Namespace != "ns" || probe.dial.Logger == nil {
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
		!wfMatch || !isHarness || harness.Worker != testWorker || harness.Log == nil {
		trial.Fatalf("%s: queue=%q throttle=%v", name, probe.queue,
			probe.gotOpts.MaxHeartbeatThrottleInterval)
	}
}

// Safety and liveness: after a used slot is released, ReserveSlot blocks until
// wait succeeds; unused releases never call wait; a live wait failure triggers
// onFatal once without retrying; canceling ctx stops wait without calling onFatal.
func TestWorkerSlotSupplier(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		mode := rapid.SampledFrom([]string{"ok", modeFail, modeCancel}).Draw(trial, "mode")
		unused := rapid.IntRange(0, 3).Draw(trial, "unused")

		synctest.Test(t, func(t *testing.T) { checkSlotSupplier(t, mode, unused) })
	})
}

func newTestSlotSupplier(
	t *testing.T, mode string, fatalCh chan<- error, cancel context.CancelFunc,
) (worker.Options, <-chan struct{}, chan<- struct{}, *int) {
	t.Helper()

	entered, release := make(chan struct{}), make(chan struct{})
	waits := 0

	opts, err := AgentWorkerOptions(fatalCh, cancel, func(wctx context.Context) error {
		waits++

		close(entered)

		select {
		case <-release:
			if mode == modeFail {
				return errSlotStuck
			}

			return nil
		case <-wctx.Done():
			return errors.Join(wctx.Err())
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	return opts, entered, release, &waits
}

func checkSlotSupplier(t *testing.T, mode string, unused int) {
	t.Helper()

	fatalCh := make(chan error, 1)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	opts, entered, release, waits := newTestSlotSupplier(t, mode, fatalCh, cancel)
	slot := opts.Tuner.GetActivityTaskSlotSupplier()

	for range unused {
		permit, rerr := slot.ReserveSlot(ctx, nil)
		if rerr != nil || permit == nil {
			t.Fatalf("unused reserve: %v, %v", permit, rerr)
		}

		slot.ReleaseSlot(nil)
	}

	if *waits != 0 {
		t.Fatalf("unused releases waited %d times", *waits)
	}

	permit, err := slot.ReserveSlot(ctx, nil)
	if err != nil || permit == nil || slot.TryReserveSlot(nil) != nil {
		t.Fatalf("first reserve: %v, %v", permit, err)
	}

	slot.MarkSlotUsed(nil)
	slot.ReleaseSlot(nil)

	done := make(chan error, 1)

	go func() {
		_, rerr := slot.ReserveSlot(ctx, nil)
		done <- rerr
	}()

	<-entered
	synctest.Wait()

	if len(done) != 0 {
		t.Fatal("ReserveSlot returned while wait was blocked")
	}

	if mode == modeCancel {
		cancel()
	} else {
		close(release)
	}

	assertSlotOutcome(ctx, t, mode, <-done, *waits, fatalCh, slot)
}

func assertSlotOutcome(
	ctx context.Context, t *testing.T, mode string, rerr error, waits int,
	fatalCh <-chan error, slot worker.SlotSupplier,
) {
	t.Helper()

	wantErr := map[string]error{
		"ok": nil, modeCancel: context.Canceled, modeFail: context.Canceled,
	}[mode]
	if waits != 1 || !errors.Is(rerr, wantErr) || (mode != modeFail && len(fatalCh) != 0) {
		t.Fatalf("%s: waits=%d err=%v fatal=%d", mode, waits, rerr, len(fatalCh))
	}

	if mode == modeFail {
		_, again := slot.ReserveSlot(context.WithoutCancel(ctx), nil)
		if !errors.Is(<-fatalCh, errSlotStuck) ||
			!errors.Is(again, context.Canceled) || ctx.Err() == nil {
			t.Fatalf("fail: again=%v ctx=%v", again, ctx.Err())
		}
	}
}
