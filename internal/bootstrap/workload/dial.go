// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	modelPort = 443
	// maxNewModel is the most new connections to the model proxy in any second.
	// The guest has the same limit, so only a hostile one gets here.
	maxNewModel = 64
	// maxLines is the most lines of one kind in the log in any linePeriod.
	maxLines   = 100
	linePeriod = 10 * time.Minute
)

var (
	// errRefused is all that a caller hears. The reason goes to the log only,
	// because it could tell the guest about the host.
	errRefused = errors.New("the host refuses this connection")
	errTooMany = errors.New("too many new connections to the model proxy")
)

// ConnectPublic installs the default public egress dialer for a local workload.
func ConnectPublic(config *supervisor.Config, allowed ...netip.AddrPort) {
	var defaults egress.Config

	defaults.Policy = egress.NewPolicy(nil, allowed...)
	config.Dial = publicDial(egress.New(defaults).Dial)
}

func publicDial(dial func(context.Context, string, uint16) (egress.Conn, error)) guestconn.Dial {
	var mutex sync.Mutex

	lines := window{limit: maxLines, period: linePeriod, passed: nil, missed: 0}
	denied := newRefusals(slog.Default())

	return func(ctx context.Context, name string, port uint16) (guestconn.Conn, error) {
		conn, err := dial(ctx, name, port)
		if err == nil {
			return conn, nil
		}

		if denied.record(ctx, name, port, err) {
			return nil, err
		}

		mutex.Lock()
		missed, ok := lines.pass(time.Now())
		mutex.Unlock()

		if ok {
			slog.Default().WarnContext(ctx, "refused a connection of the guest",
				"name", name, "port", port, "reason", err, "unlogged", missed)
		}

		return nil, err
	}
}

// modelDialer connects a guest to its model proxy and delegates other targets.
type modelDialer struct {
	log             *slog.Logger
	connect         func(ctx context.Context, name string, port uint16) (*llmproxy.Tunnel, error)
	outside         guestconn.Dial
	localTokenHosts []string

	mutex sync.Mutex
	// Dials to a proxy authority count in started and have their own lines.
	started, modelLines, otherLines window
}

func newModelDialer(
	log *slog.Logger,
	proxy *llmproxy.Proxy,
	localTokenHosts ...string,
) *modelDialer {
	lines := window{limit: maxLines, period: linePeriod, passed: nil, missed: 0}

	return &modelDialer{ //nolint:exhaustruct_v5 // The mutex starts unlocked.
		log: log, connect: proxy.Connect, outside: nil, localTokenHosts: localTokenHosts,
		modelLines: lines, otherLines: lines,
		started: window{limit: maxNewModel, period: time.Second, passed: nil, missed: 0},
	}
}

// Dial is a [guestconn.Dial]. It sends exact proxy authorities to the proxy.
//
//nolint:ireturn // As guestconn.Dial.
func (d *modelDialer) Dial(
	ctx context.Context, name string, port uint16,
) (guestconn.Conn, error) {
	var tunnel guestconn.Conn

	model, reserved := d.proxyTarget(name, port)
	err := llmproxy.ErrTarget

	switch {
	case !model && !reserved && d.outside != nil:
		tunnel, err = d.outside(ctx, name, port)
	case !model:
	case !d.start():
		err = errTooMany
	default:
		tunnel, err = d.connect(ctx, name, port)
	}

	if !errors.Is(err, network.ErrDenied) {
		d.record(ctx, model, slog.String("name", name), slog.Int("port", int(port)), err)
	}

	if err != nil {
		return nil, errRefused
	}

	return tunnel, nil
}

func (d *modelDialer) proxyTarget(name string, port uint16) (bool, bool) {
	model := port == modelPort &&
		(name == llmproxy.Name || slices.Contains(d.localTokenHosts, name))
	// The public dialer also folds case and removes one final dot.
	reserved := slices.Contains(d.localTokenHosts, strings.TrimSuffix(strings.ToLower(name), "."))

	return model, reserved
}

func (d *modelDialer) start() bool {
	d.mutex.Lock()
	defer d.mutex.Unlock()

	_, ok := d.started.pass(time.Now())

	return ok
}

// record logs how a dial ended. The guest can cause any number of dials, so a
// line can stand for more than one: unlogged counts those without a line since
// the last one of the same kind. The caller of Dial has checked the name's form.
func (d *modelDialer) record(ctx context.Context, model bool, name, port slog.Attr, err error) {
	lines := &d.otherLines
	if model {
		lines = &d.modelLines
	}

	d.mutex.Lock()
	missed, ok := lines.pass(time.Now())
	d.mutex.Unlock()

	if !ok {
		return
	}

	unlogged := slog.Int("unlogged", missed)

	// ast-grep-ignore: fault-handling-002 -- Dial also returns a refusal to the guest.
	if err != nil {
		d.log.LogAttrs(ctx, slog.LevelWarn, "refused a connection of the guest",
			name, port, slog.Any("reason", err), unlogged)

		return
	}

	d.log.LogAttrs(ctx, slog.LevelInfo, "connected the guest", name, port, unlogged)
}

// window lets at most limit events pass in any period.
type window struct {
	limit  int
	period time.Duration
	passed []time.Time // The events of the last period, at most limit.
	missed int         // The events that didn't pass since the last one that did.
}

// pass reports whether an event at now passes, and how many before it didn't.
func (w *window) pass(now time.Time) (int, bool) {
	for len(w.passed) > 0 && now.Sub(w.passed[0]) >= w.period {
		w.passed = w.passed[1:]
	}

	if len(w.passed) >= w.limit {
		w.missed++

		return 0, false
	}

	missed := w.missed
	w.missed = 0
	w.passed = append(w.passed, now)

	return missed, true
}

// allowModel lets the programs of a new container use the model proxy that has
// this CA certificate. The main process and each command of exec get the
// variables. Those that params has already come later, so they win.
func allowModel(
	params *guestv1.ContainerCreateParams, provider llmprofile.Provider, certificate []byte,
) {
	env := []string{}

	switch provider {
	case llmprofile.ClaudeCode:
		env = []string{
			"ANTHROPIC_BASE_URL=https://" + llmproxy.Name,
			// Claude Code needs one to start. The gateway puts the real one there.
			"CLAUDE_CODE_OAUTH_TOKEN=" + llmproxy.Placeholder,
			"NODE_EXTRA_CA_CERTS=" + shared.CACertificatePath,
		}
	case llmprofile.Codex:
		// Codex reads its base URLs and inert auth file from the agents' image.
		env = []string{"CODEX_CA_CERTIFICATE=" + shared.CACertificatePath}
	case llmprofile.Agy:
		env = []string{
			"CLOUD_CODE_URL=https://" + llmproxy.Name,
			"USER_INFO_OVERRIDE_URL=https://" + llmproxy.Name + "/oauth2/v2/userinfo",
			"AGY_CA_CERT=" + shared.CACertificatePath,
		}
	case llmprofile.AnthropicAPI, llmprofile.GeminiAPI, llmprofile.OpenAIAPI:
		// --llm-profile refuses these, so no program's variables fit them.
	}

	if params.Env != nil {
		env = slices.Concat(env, *params.Env)
	}

	params.Env = &env
	params.Names = &[]string{llmproxy.Name}
	params.CaCertificate = new(string(certificate))
}
