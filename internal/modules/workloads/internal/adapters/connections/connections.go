// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package connections

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	// maxOpen is the most connections of programs that the proxy carries at once.
	maxOpen = 64
	// maxNewModel is the most new connections to the model proxy in any second.
	maxNewModel = 64
	// maxLines is the most lines of one kind in the log in any linePeriod.
	maxLines   = 100
	linePeriod = 10 * time.Minute
	httpsPort  = 443
)

var (
	errTooMany = errors.New("too many connections")
	errNoRoute = errors.New("the model proxy answers for configured names on port 443 only")
)

// Stream has the two directions of bytes of a program's connection.
type Stream interface {
	// Read gets what the program sends, and returns io.EOF once the program has ended that direction. Write sends to
	// the program. Close breaks the connection, and ends a Read or a Write that waits.
	io.ReadWriteCloser
	// CloseWrite ends what the program receives.
	CloseWrite() error
}

// Program is one connection that a program of the workload has made. The proxy opens it or refuses it, once.
type Program interface {
	// Target is the name and the port that the program connects to. They're what the guest claims.
	Target() (name string, port uint16)
	// Open accepts the connection.
	Open(ctx context.Context) (Stream, error)
	// Refuse ends the connection, without a reason.
	Refuse(ctx context.Context)
}

// Programs has the connections of the workload's programs.
type Programs interface {
	// Next waits for the next connection. An error means that there are no more.
	Next(ctx context.Context) (Program, error)
}

// Conn is a connection to a site. CloseWrite ends what it receives.
type Conn = interface {
	net.Conn
	CloseWrite() error
}

// Dialer connects to a name and a port. With an error, the connection is nil.
type Dialer interface {
	Dial(ctx context.Context, name string, port uint16) (Conn, error)
}

// Endpoint ends the encrypted connections of the workload's programs, with certificates of the workload's authority.
type Endpoint interface {
	// Hosts are the names of the model proxy, such as llm.afakt.internal.
	Hosts() []string
	// Serve ends the encryption of a connection to host on port 443, and answers its requests until the connection or
	// ctx ends. Host is one of Hosts, or a host with a credential.
	Serve(ctx context.Context, host string, conn net.Conn)
}

// Models is what the module models gives the proxy.
type Models interface {
	Endpoint
	// Certificate is the workload's certificate authority as PEM.
	Certificate() []byte
}

// Config is what a [Router] needs.
type Config struct {
	Log      *slog.Logger
	Endpoint Endpoint
	// Brokered are the hosts, apart from the model proxy's, whose connections on port 443 the endpoint takes.
	Brokered []string
	// Outside connects to every other destination.
	Outside Dialer
}

// Router gives each connection its way.
type Router struct {
	config Config
	open   chan struct{} // the places for connections

	mutex                          sync.Mutex
	started, modelLines, siteLines window
}

// New returns a Router.
func New(config Config) *Router {
	lines := window{limit: maxLines, period: linePeriod, passed: nil, missed: 0}

	return &Router{ //nolint:exhaustruct_v5 // The mutex starts unlocked.
		config: config, open: make(chan struct{}, maxOpen),
		started:    window{limit: maxNewModel, period: time.Second, passed: nil, missed: 0},
		modelLines: lines, siteLines: lines,
	}
}

// Run takes the connections of programs until ctx ends, and returns once each one has ended. It returns an error if
// the connections stop by themselves.
func (r *Router) Run(ctx context.Context, programs Programs) error {
	var running sync.WaitGroup

	defer running.Wait()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	for {
		program, err := programs.Next(ctx)
		if ctx.Err() != nil {
			return nil
		}

		if err != nil {
			return fmt.Errorf("take the connections of programs: %w", err)
		}

		select {
		case r.open <- struct{}{}:
			running.Go(func() {
				defer func() { <-r.open }()

				r.carry(ctx, program)
			})
		default:
			name, port := program.Target()
			r.refuse(ctx, program, false, name, port, errTooMany)
		}
	}
}

// way is where a connection goes.
type way int

const (
	nowhere  way = iota
	model        // to the model proxy
	brokered     // to the endpoint, for a host with a credential
	outside      // to the site, unread
)

// route returns the way of a connection, and for the endpoint, the host's name.
func (r *Router) route(name string, port uint16) (way, string) {
	// The public dialer also folds case and removes one final dot.
	canonical := strings.TrimSuffix(strings.ToLower(name), ".")
	if port == httpsPort && slices.Contains(r.config.Brokered, canonical) {
		return brokered, canonical
	}

	switch domain.RouteTo(name, port, r.config.Endpoint.Hosts()...) {
	case domain.Model:
		return model, name
	case domain.Outside:
		return outside, ""
	case domain.Nowhere:
	}

	return nowhere, ""
}

func (r *Router) carry(ctx context.Context, program Program) {
	name, port := program.Target()

	switch to, host := r.route(name, port); to {
	case model:
		if !r.start() {
			r.refuse(ctx, program, true, name, port, errTooMany)

			return
		}

		r.serve(ctx, program, host, true, name, port)
	case brokered:
		r.serve(ctx, program, host, false, name, port)
	case outside:
		r.splice(ctx, program, name, port)
	case nowhere:
		r.refuse(ctx, program, false, name, port, errNoRoute)
	}
}

// serve gives a connection to the endpoint.
func (r *Router) serve(
	ctx context.Context,
	program Program,
	host string,
	isModel bool,
	name string,
	port uint16,
) {
	stream, err := program.Open(ctx)
	if err != nil {
		r.refuse(ctx, program, isModel, name, port, err)

		return
	}

	r.record(ctx, isModel, name, port, nil)

	conn, finish := over(ctx, stream)
	defer finish()

	r.config.Endpoint.Serve(ctx, host, conn)
}

// splice connects a program to its site, and passes the bytes on both ways.
func (r *Router) splice(ctx context.Context, program Program, name string, port uint16) {
	site, err := r.config.Outside.Dial(ctx, name, port)
	if err != nil {
		r.refuse(ctx, program, false, name, port, err)

		return
	}

	defer func() { _ = site.Close() }()

	stream, err := program.Open(ctx)
	if err != nil {
		r.refuse(ctx, program, false, name, port, err)

		return
	}

	r.record(ctx, false, name, port, nil)
	join(ctx, stream, site)
}

func (r *Router) refuse(
	ctx context.Context,
	program Program,
	isModel bool,
	name string,
	port uint16,
	why error,
) {
	r.record(ctx, isModel, name, port, why)
	program.Refuse(ctx)
}

func (r *Router) start() bool {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	_, ok := r.started.pass(time.Now())

	return ok
}

// record logs how a connection started. The guest can cause any number, so a line can stand for more than one:
// unlogged counts those without a line since the last one of the same kind.
func (r *Router) record(
	ctx context.Context,
	isModel bool,
	name string,
	port uint16,
	refusal error,
) {
	lines := &r.siteLines
	if isModel {
		lines = &r.modelLines
	}

	r.mutex.Lock()
	missed, ok := lines.pass(time.Now())
	r.mutex.Unlock()

	if !ok {
		return
	}

	attrs := []slog.Attr{
		slog.String("name", name),
		slog.Int("port", int(port)),
		slog.Int("unlogged", missed),
	}

	if refusal != nil {
		r.config.Log.LogAttrs(ctx, slog.LevelWarn, "refused a connection of the guest",
			append(attrs, slog.Any("reason", refusal))...)

		return
	}

	r.config.Log.LogAttrs(ctx, slog.LevelInfo, "connected the guest", attrs...)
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
