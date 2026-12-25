// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker //nolint:testpackage // Exercise shutdown ordering through workerDeps.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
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
	testWorker   = "alpha"
	caseUnnamed  = "unnamed"
	caseUnusable = "unsupported"
	caseDialFail = "dial-fail"
	fullSeq      = "checksum dial wf act start serve stop close"
)

var (
	errFakeUnsupported = errors.New(caseUnusable)
	errFakeDial        = errors.New("dial failed")
	errFakeStart       = errors.New("start failed")
	errFakeFatal       = errors.New("fatal temporal error")
	errFakeServe       = errors.New("serve failed")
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
func (w *fakePoller) Start() error            { w.events <- "start"; return w.startErr } //nolint:nlreturn // Stub.

//nolint:gochecknoglobals // Shared rapid case table.
var stopCases = []struct {
	name   string
	err    error
	events string
}{
	{caseUnnamed, nil, "serve"}, {caseUnusable, errFakeUnsupported, ""},
	{caseDialFail, errFakeDial, "checksum dial"},
	{"start-fail", errFakeStart, "checksum dial wf act start close"},
	{"idle-cancel", nil, fullSeq}, {"active-cancel", nil, fullSeq},
	{"fatal-sdk", errFakeFatal, fullSeq}, {"serve-fail", errFakeServe, fullSeq},
}

type stopProbe struct {
	events  chan string
	gotOpts worker.Options
	queue   string
	dial    client.Options
	sum     string
	poller  *fakePoller
}

func (p *stopProbe) deps(ctx context.Context, name string, cancel context.CancelFunc) workerDeps {
	return workerDeps{
		supported: func() error {
			if name == caseUnusable {
				return errFakeUnsupported
			}

			return nil
		},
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
			rctx context.Context, _ workload.LocalOptions, _ []string, _, _ io.Writer,
		) (string, int, error) {
			<-rctx.Done()

			return "", -1, rctx.Err()
		},
		view: func(context.Context, string) (workload.LocalView, error) {
			return workload.LocalView{}, nil //nolint:exhaustruct_v5 // Unused in unit test.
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
		done := make(chan struct{})
		harness, _ := p.poller.act.(*activities.AgentHarness)
		launch := workload.AgentLaunch{
			LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: testWorker,
			Harness: "claude", LLMProfile: "claude-code:primary",
			ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "hi",
		}

		go func() { defer close(done); _, _ = harness.RunHarness(ctx, launch) }()

		cancel()
		<-done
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
		scenario := rapid.SampledFrom(stopCases).Draw(trial, "case")
		ver := rapid.SampledFrom([]string{"", "v1.2.3"}).Draw(trial, "version")

		var (
			probe stopProbe
			cfg   config.Config
		)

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
		if !errors.Is(err, scenario.err) || (scenario.err == nil && err != nil) ||
			!slices.Equal(got, want) {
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
	if name == caseUnnamed || name == caseUnusable {
		return
	}

	wantSum := ver
	if wantSum == "" {
		wantSum = "dev"
	}

	if probe.sum != wantSum || probe.dial.HostPort != "127.0.0.1:7233" ||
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

	if probe.queue != "agents/alpha" ||
		probe.gotOpts.MaxHeartbeatThrottleInterval != 10*time.Second ||
		!wfMatch || !isHarness || harness.Worker != testWorker || harness.Log == nil {
		trial.Fatalf("%s: queue=%q throttle=%v wf=%T act=%T",
			name, probe.queue, probe.gotOpts.MaxHeartbeatThrottleInterval,
			probe.poller.wf, probe.poller.act)
	}
}
