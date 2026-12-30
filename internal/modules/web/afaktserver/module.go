// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what the server gets from the module web: the listeners of the web
// UI, on a configuration that the server passes in.
package afaktserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/web"
	"go.tbhb.dev/afakt/internal/modules/web/internal/site"
	"go.tbhb.dev/afakt/internal/platform/health"
)

var (
	errNoRule     = errors.New("unauthenticated-bind: the program didn't say where it can listen")
	errRefused    = errors.New("unauthenticated-bind")
	errStarted    = errors.New("the web UI can start only once")
	errNotStarted = errors.New("the web UI can run only once, after a start without an error")
)

// Deps is what the server passes to the module.
type Deps struct {
	Config web.Config
	// Log gets what the listeners report. Without it, the module logs nothing.
	Log *slog.Logger
	// Permits says whether the server can listen on an address without a sign-in. Without it,
	// a web UI with an origin doesn't start.
	Permits func(netip.Addr) bool
	// Listen opens a listener. Without it, the module uses net.ListenConfig.
	Listen func(ctx context.Context, network, address string) (net.Listener, error)
}

// Module is the web UI of one server.
type Module struct {
	log       *slog.Logger
	listen    func(ctx context.Context, network, address string) (net.Listener, error)
	addresses []string // The host:port pairs, which New has checked. None without an origin.
	routes    *site.Routes
	handler   http.Handler

	lock      sync.Mutex
	started   bool // Start has been called.
	ready     bool // Start has ended without an error, and Run hasn't taken the listeners.
	listeners []net.Listener
}

// New checks the configuration and builds the web UI. It doesn't open a port.
func New(deps Deps) (*Module, error) {
	addresses, err := checked(deps.Config, deps.Permits)
	if err != nil {
		return nil, err
	}

	routes := site.NewRoutes()

	handler, err := site.New(deps.Config.Origin, routes)
	if err != nil {
		return nil, fmt.Errorf("web: %w", err)
	}

	listen := deps.Listen
	if listen == nil {
		listen = new(net.ListenConfig).Listen
	}

	log := deps.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}

	return &Module{
		log: log, listen: listen, addresses: addresses, routes: routes, handler: handler,
		lock: sync.Mutex{}, started: false, ready: false, listeners: nil,
	}, nil
}

// checked returns where the web UI listens, which is nowhere without an origin.
func checked(config web.Config, permits func(netip.Addr) bool) ([]string, error) {
	err := config.Validate()
	if err != nil {
		return nil, fmt.Errorf("web: %w", err)
	}

	if config.Origin == "" {
		return nil, nil
	}

	if permits == nil {
		return nil, errNoRule
	}

	addresses := make([]string, 0, len(config.Addresses))

	for _, address := range config.Addresses {
		host, err := netip.ParseAddr(address)
		if err != nil || !permits(host) {
			return nil, fmt.Errorf("%w: web.addresses %q", errRefused, address)
		}

		addresses = append(addresses, net.JoinHostPort(address, strconv.Itoa(int(config.Port))))
	}

	return addresses, nil
}

// Routes is where the handlers of API groups register the routes that a browser can use,
// before Start. The result is a webroutes.Registry.
func (m *Module) Routes() *site.Routes {
	return m.routes
}

// Start opens a listener on each address, or none. It doesn't answer yet: Run does.
func (m *Module) Start(ctx context.Context) error {
	m.lock.Lock()
	defer m.lock.Unlock()

	if m.started {
		return errStarted
	}

	m.started = true
	m.routes.Close()

	listeners := make([]net.Listener, 0, len(m.addresses))

	for _, address := range m.addresses {
		listener, err := m.listen(ctx, "tcp", address)
		if err != nil {
			err = fmt.Errorf("listen on %s of web.addresses and web.port: %w", address, err)

			return errors.Join(err, closeAll(listeners))
		}

		listeners = append(listeners, listener)
	}

	m.listeners, m.ready = listeners, true

	return nil
}

// Run answers on the listeners until ctx ends, and then drains them. When one of them fails,
// it ends the others and returns the error. With a ctx that has ended already, it only
// closes them.
func (m *Module) Run(ctx context.Context) error {
	m.lock.Lock()
	listeners, ready := m.listeners, m.ready
	m.listeners, m.ready = nil, false
	m.lock.Unlock()

	switch {
	case ctx.Err() != nil:
		return closeAll(listeners)
	case !ready:
		return errNotStarted
	case len(listeners) == 0: // A return would tell the program to stop.
		<-ctx.Done()

		return nil
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan error, len(listeners))
	for _, listener := range listeners {
		go func() { done <- m.serve(ctx, listener) }()
	}

	var result error

	for range listeners {
		result = errors.Join(result, <-done)

		cancel()
	}

	return result
}

// serve answers on listener until ctx ends or the listener fails.
func (m *Module) serve(ctx context.Context, listener net.Listener) error {
	srv := health.Server(m.handler)
	// Otherwise net/http answers OPTIONS * itself, without the checks of the handler.
	srv.DisableGeneralOptionsHandler = true

	err := health.Run(ctx, m.log, listener, srv, "listening for the web UI")
	// A connection that's still open at the deadline of the drain gets closed here.
	if errors.Is(err, context.DeadlineExceeded) {
		err = nil
	}

	return errors.Join(err, srv.Close())
}

func closeAll(listeners []net.Listener) error {
	var result error
	for _, listener := range listeners {
		result = errors.Join(result, listener.Close())
	}

	return result
}
