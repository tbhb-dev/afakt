// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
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
	errNoRoute = errors.New("the model proxy answers for configured names on port 443 only")
)

// Denial is the error of a connection that the egress rules refuse, as a [Dialer]
// returns it.
type Denial interface {
	error
	// DeniedRule names the rule. It's empty for a name of afakt itself.
	DeniedRule() string
}

// Conn is the other side of a guest's connection. CloseWrite ends what it receives.
type Conn = interface {
	net.Conn
	CloseWrite() error
}

// Dialer connects a guest to a name and a port. With an error, the connection is nil.
type Dialer interface {
	Dial(ctx context.Context, name string, port uint16) (Conn, error)
}

// PublicDialer connects a guest to public destinations, and logs why it can't.
type PublicDialer struct {
	log    *slog.Logger
	public Dialer
	denied *refusals

	mutex sync.Mutex
	lines window
}

// NewPublicDialer returns a PublicDialer that connects through public.
func NewPublicDialer(log *slog.Logger, public Dialer) *PublicDialer {
	return &PublicDialer{ //nolint:exhaustruct_v5 // The mutex starts unlocked.
		log: log, public: public, denied: newRefusals(log),
		lines: window{limit: maxLines, period: linePeriod, passed: nil, missed: 0},
	}
}

// Dial is as [Dialer] says.
//
//nolint:ireturn // A connection keeps the type that the adapter gives it.
func (d *PublicDialer) Dial(ctx context.Context, name string, port uint16) (Conn, error) {
	conn, err := d.public.Dial(ctx, name, port)
	if err == nil {
		return conn, nil
	}

	if d.denied.record(ctx, name, port, err) {
		return nil, errors.Join(err)
	}

	d.mutex.Lock()
	missed, ok := d.lines.pass(time.Now())
	d.mutex.Unlock()

	if ok {
		d.log.WarnContext(ctx, refusedMsg,
			"name", name, "port", port, "reason", err, "unlogged", missed)
	}

	return nil, errors.Join(err)
}

// ModelDialer connects a guest to its model proxy and delegates other targets.
type ModelDialer struct {
	log        *slog.Logger
	proxy      Dialer
	outside    Dialer
	tokenHosts []string

	mutex sync.Mutex
	// Dials to a proxy authority count in started and have their own lines.
	started, modelLines, otherLines window
}

// NewModelDialer returns a ModelDialer for a proxy that also answers for
// tokenHosts. Without outside, it refuses every other target.
func NewModelDialer(
	log *slog.Logger, proxy, outside Dialer, tokenHosts ...string,
) *ModelDialer {
	lines := window{limit: maxLines, period: linePeriod, passed: nil, missed: 0}

	return &ModelDialer{ //nolint:exhaustruct_v5 // The mutex starts unlocked.
		log: log, proxy: proxy, outside: outside, tokenHosts: tokenHosts,
		modelLines: lines, otherLines: lines,
		started: window{limit: maxNewModel, period: time.Second, passed: nil, missed: 0},
	}
}

// Dial sends exact proxy authorities to the proxy. Each refusal has the same error.
//
//nolint:ireturn // The proxy and the public dialer have different types.
func (d *ModelDialer) Dial(ctx context.Context, name string, port uint16) (Conn, error) {
	var conn Conn

	route := domain.RouteTo(name, port, d.tokenHosts...)
	err := errNoRoute

	switch {
	case route == domain.Outside && d.outside != nil:
		conn, err = d.outside.Dial(ctx, name, port)
	case route != domain.Model:
	case !d.start():
		err = errTooMany
	default:
		conn, err = d.proxy.Dial(ctx, name, port)
	}

	if _, denied := errors.AsType[Denial](err); !denied {
		d.record(ctx, route == domain.Model,
			slog.String("name", name), slog.Int("port", int(port)), err)
	}

	if err != nil {
		return nil, errRefused
	}

	return conn, nil
}

func (d *ModelDialer) start() bool {
	d.mutex.Lock()
	defer d.mutex.Unlock()

	_, ok := d.started.pass(time.Now())

	return ok
}

// record logs how a dial ended. The guest can cause any number of dials, so a
// line can stand for more than one: unlogged counts those without a line since
// the last one of the same kind. The caller of Dial has checked the name's form.
func (d *ModelDialer) record(ctx context.Context, model bool, name, port slog.Attr, err error) {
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
