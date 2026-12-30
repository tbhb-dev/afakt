// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"net"
	"net/http"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/web/afaktserver"
)

// counted is a listener that only counts whether it's open.
type counted struct{ open *int }

func (c counted) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (c counted) Addr() net.Addr            { return &net.TCPAddr{IP: nil, Port: 0, Zone: ""} }
func (c counted) Close() error {
	*c.open--

	return nil
}

// order is a module with what the calls so far should have done to it.
type order struct {
	built                      *afaktserver.Module
	open, addresses            int
	started, registered, taken bool
}

func newOrder(run *rapid.T) *order {
	state := &order{
		built: nil, open: 0,
		addresses: rapid.IntRange(1, 3).Draw(run, "addresses"),
		started:   false, registered: false, taken: false,
	}

	built, err := afaktserver.New(deps(config(state.addresses),
		func(context.Context, string, string) (net.Listener, error) {
			state.open++

			return counted{&state.open}, nil
		}))
	if err != nil || built == nil {
		panic(err) // Fatal doesn't end the flow for nilaway.
	}

	state.built = built

	return state
}

func (o *order) handle(run *rapid.T) {
	err := o.built.Routes().Handle("GET "+route, http.NotFoundHandler())
	if (err == nil) != (!o.started && !o.registered) {
		run.Fatalf("Handle after start %t, again %t: %v", o.started, o.registered, err)
	}

	o.registered = o.registered || err == nil
}

func (o *order) start(ctx context.Context, run *rapid.T) {
	err := o.built.Start(ctx)
	if (err == nil) == o.started {
		run.Fatalf("Start a second time %t: %v", o.started, err)
	}

	o.started = true
}

// run calls Run with a context that has ended.
func (o *order) run(ended context.Context, run *rapid.T) {
	err := o.built.Run(ended)
	if err != nil {
		run.Fatal(err)
	}

	o.taken = o.taken || o.started
}

func (o *order) check(run *rapid.T) {
	want := 0
	if o.started && !o.taken {
		want = o.addresses
	}

	if o.open != want {
		run.Fatalf("%d listeners open, want %d", o.open, want)
	}
}

// In any order of the calls, a route registers only before Start, Start opens the
// listeners once, and a Run whose context has ended leaves none open.
func TestAnyOrder(t *testing.T) {
	t.Parallel()

	ended, cancel := context.WithCancel(context.Background())
	cancel()

	rapid.Check(t, func(run *rapid.T) {
		state := newOrder(run)
		run.Repeat(map[string]func(*rapid.T){
			"handle": state.handle,
			"start":  func(run *rapid.T) { state.start(ended, run) },
			"run":    func(run *rapid.T) { state.run(ended, run) },
			"":       state.check,
		})
	})
}

// A Run without a Start says so, and doesn't wait for a context that may never end.
func TestRunNeedsStart(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), patience)
	defer cancel()

	err := module(t, deps(config(1), new(opened).listen)).Run(ctx)
	if err == nil {
		t.Error("Run without Start")
	}
}
