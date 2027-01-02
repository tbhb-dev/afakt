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
	"net/netip"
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
type Program struct {
	// Name and Port are what the program connects to. They're what the guest claims.
	Name string
	Port uint16
	// Open accepts the connection.
	Open func(ctx context.Context) (Stream, error)
	// Refuse ends the connection, without a reason.
	Refuse func(ctx context.Context)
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

// Models is what the module models gives the proxy: the model proxy of the workload, which ends the encryption of a
// connection with a certificate of the workload's authority, and answers its requests.
type Models interface {
	// Dial opens a connection to the model proxy, on port 443 of one of ModelHosts or of a host with a credential.
	// It waits for Run.
	Dialer
	// ModelHosts are the names of the model proxy, such as llm.afakt.internal.
	ModelHosts() []string
	// CertificatePEM is the certificate of the workload's authority.
	CertificatePEM() []byte
	// Run serves the model proxy's connections until ctx ends. Call it once.
	Run(ctx context.Context) error
}

// Names has the names that the guest knows by a virtual address.
type Names interface {
	Name(address netip.Addr) (string, bool)
}

// Config is what a [Router] needs.
type Config struct {
	Log *slog.Logger
	// Proxy connects to the model proxy.
	Proxy Dialer
	// ModelHosts are those of [Models].
	ModelHosts []string
	// Brokered are the hosts with a credential, whose connections on port 443 the model proxy takes too.
	Brokered []string
	// Outside connects to every other destination.
	Outside Dialer
	// Names gives the name behind a virtual address. Nil has none.
	Names Names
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

	router := new(Router)
	router.config, router.open = config, make(chan struct{}, maxOpen)
	router.started = window{limit: maxNewModel, period: time.Second, passed: nil, missed: 0}
	router.modelLines, router.siteLines = lines, lines

	return router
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
			r.refuse(ctx, program, false, errTooMany)
		}
	}
}

// way is where a connection goes.
type way int

const (
	nowhere  way = iota
	model        // to the model proxy
	brokered     // to the model proxy, for a host with a credential
	outside      // to the site, unread
)

// route returns the way of a connection, and the name to dial.
func (r *Router) route(name string, port uint16) (way, string) {
	// The public dialer also folds case and removes one final dot.
	canonical := strings.TrimSuffix(strings.ToLower(name), ".")
	if port == httpsPort && slices.Contains(r.config.Brokered, canonical) {
		return brokered, canonical
	}

	switch domain.RouteTo(name, port, r.config.ModelHosts...) {
	case domain.Model:
		return model, name
	case domain.Outside:
		return outside, name
	case domain.Nowhere:
	}

	return nowhere, ""
}

// named puts the name of a lookup in place of the virtual address that a program connects to. A virtual address
// that no lookup gave stays, and the dialer refuses its range.
func (r *Router) named(name string) string {
	address, err := netip.ParseAddr(name)
	if err != nil || r.config.Names == nil {
		return name
	}

	if known, found := r.config.Names.Name(address); found {
		return known
	}

	return name
}

func (r *Router) carry(ctx context.Context, program Program) {
	program.Name = r.named(program.Name)

	switch to, host := r.route(program.Name, program.Port); to {
	case model:
		if !r.start() {
			r.refuse(ctx, program, true, errTooMany)

			return
		}

		r.splice(ctx, program, r.config.Proxy, host, true)
	case brokered:
		r.splice(ctx, program, r.config.Proxy, host, false)
	case outside:
		r.splice(ctx, program, r.config.Outside, host, false)
	case nowhere:
		r.refuse(ctx, program, false, errNoRoute)
	}
}

// splice connects a program to host through to, and passes the bytes on both ways.
func (r *Router) splice(
	ctx context.Context,
	program Program,
	to Dialer,
	host string,
	isModel bool,
) {
	site, err := to.Dial(ctx, host, program.Port)
	if err != nil {
		r.refuse(ctx, program, isModel, err)

		return
	}

	defer func() { _ = site.Close() }()

	stream, err := program.Open(ctx)
	if err != nil {
		r.refuse(ctx, program, isModel, err)

		return
	}

	r.record(ctx, isModel, program, nil)
	join(ctx, stream, site)
}

func (r *Router) refuse(ctx context.Context, program Program, isModel bool, why error) {
	r.record(ctx, isModel, program, why)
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
func (r *Router) record(ctx context.Context, isModel bool, program Program, refusal error) {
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
		slog.String("name", program.Name),
		slog.Int("port", int(program.Port)),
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
