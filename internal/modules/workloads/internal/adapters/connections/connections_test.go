// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/modules/workloads/internal/adapters/connections:connections_test \
//	  --test_arg=-rapid.seed=SEED

package connections_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
)

const (
	model  = "llm.afakt.internal"
	agy    = "oauth2.googleapis.com"
	github = "api.github.com"
)

var (
	errOut  = errors.New("out of reach")
	errGone = errors.New("the guest is gone")
)

// empty is the stream of a program that sends nothing.
type empty struct{}

func (empty) Read([]byte) (int, error)       { return 0, io.EOF }
func (empty) Write(data []byte) (int, error) { return len(data), nil }
func (empty) Close() error                   { return nil }
func (empty) CloseWrite() error              { return nil }

// program records what became of its connection.
type program struct {
	name   string
	port   uint16
	broken bool // Open fails

	mutex           sync.Mutex
	opened, refused int
}

func (p *program) Target() (string, uint16) { return p.name, p.port }

//nolint:ireturn // It has to be a Program for the tests.
func (p *program) Open(context.Context) (connections.Stream, error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	if p.broken {
		return nil, errGone
	}

	p.opened++

	return empty{}, nil
}

func (p *program) Refuse(context.Context) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	p.refused++
}

func (p *program) became() (int, int) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	return p.opened, p.refused
}

// to is a program that connects to name and port.
func to(name string, port uint16) *program {
	made := new(program)
	made.name, made.port = name, port

	return made
}

// many is this many programs that connect to the same name and port.
func many(count int, name string, port uint16) []*program {
	all := make([]*program, 0, count)
	for range count {
		all = append(all, to(name, port))
	}

	return all
}

// listed gives these programs, and then ends with err.
type listed struct {
	programs []*program
	err      error
}

//nolint:ireturn // It has to be Programs for the tests.
func (l *listed) Next(ctx context.Context) (connections.Program, error) {
	if len(l.programs) == 0 {
		if l.err != nil {
			return nil, l.err
		}

		<-ctx.Done()

		return nil, ctx.Err()
	}

	next := l.programs[0]
	l.programs = l.programs[1:]

	return next, nil
}

// world records what the router asks of its endpoint and its dialer.
type world struct {
	mutex  sync.Mutex
	served []string
	dialed []string
	hold   bool // Serve waits for the end of the proxy
}

func (w *world) Hosts() []string { return []string{model, agy} }

func (w *world) Serve(ctx context.Context, host string, _ net.Conn) {
	w.mutex.Lock()
	w.served = append(w.served, host)
	hold := w.hold
	w.mutex.Unlock()

	if hold {
		<-ctx.Done()
	}
}

//nolint:ireturn // It has to be a Dialer for the tests.
func (w *world) Dial(_ context.Context, name string, port uint16) (connections.Conn, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	w.dialed = append(w.dialed, name+":"+strconv.Itoa(int(port)))

	return nil, errOut
}

func router(seen *world, log io.Writer) *connections.Router {
	return connections.New(connections.Config{
		Log: slog.New(
			slog.NewJSONHandler(log, nil),
		),
		Endpoint: seen,
		Brokered: []string{github},
		Outside:  seen,
	})
}

// run gives the router these programs, and ends it once each one has been dealt with.
func run(t *testing.T, seen *world, log io.Writer, programs ...*program) error {
	t.Helper()

	return router(seen, log).Run(t.Context(), &listed{programs: programs, err: errGone})
}

// spellings are names that a guest could try to reach the proxy's own hosts with, and others.
func spellings() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.SampledFrom([]string{model, agy, github}),
		rapid.Custom(func(run *rapid.T) string {
			name := []byte(rapid.SampledFrom([]string{model, agy, github}).Draw(run, "name"))
			place := rapid.IntRange(0, len(name)-1).Draw(run, "place")
			name[place] ^= 0x20 // A letter's other case, or another character.

			return string(
				name,
			) + rapid.SampledFrom([]string{"", ".", "..", ":443", " "}).
				Draw(run, "end")
		}),
		rapid.SampledFrom(
			[]string{"", "github.com", "api.github.com.evil.test", "localhost", "10.0.0.1"},
		),
		rapid.String(),
	)
}

// Safety: the endpoint takes only port 443 of its own hosts, in their exact spelling for the model proxy. The model's
// name is never dialed, and a host with a credential never goes on unread on port 443, in any spelling. Each
// connection is opened or refused, never both.
func TestEachConnectionGoesOneWay(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		name := spellings().Draw(run, "name")
		port := rapid.OneOf(rapid.Just(uint16(443)), rapid.Just(uint16(80)), rapid.Uint16()).
			Draw(run, "port")
		made := to(name, port)
		seen := new(world)

		err := router(
			seen,
			io.Discard,
		).Run(context.Background(), &listed{programs: []*program{made}, err: errGone})
		if !errors.Is(err, errGone) {
			run.Fatalf("got %v", err)
		}

		opened, refused := made.became()
		if opened+refused != 1 {
			run.Fatalf("opened %d times and refused %d times", opened, refused)
		}

		if wrong := misrouted(seen, name, port); wrong != "" {
			run.Fatalf("%q port %d: %s", name, port, wrong)
		}
	})
}

// misrouted says what went a way that it may not, or nothing.
func misrouted(seen *world, name string, port uint16) string {
	canonical := strings.TrimSuffix(strings.ToLower(name), ".")

	switch {
	case len(seen.served) == 1 && !mayServe(name, canonical, port):
		return "the endpoint took it as " + seen.served[0]
	case len(seen.dialed) != 0 && ofTheProxy(canonical, port):
		return "it was dialed as " + seen.dialed[0]
	default:
		return ""
	}
}

// mayServe reports whether the endpoint may take a connection.
func mayServe(name, canonical string, port uint16) bool {
	modelHost := canonical == model || canonical == agy

	return port == 443 && (canonical == github || modelHost && name == canonical)
}

// ofTheProxy reports whether a connection may never go on unread.
func ofTheProxy(canonical string, port uint16) bool {
	return canonical == model || canonical == agy || canonical == github && port == 443
}

// Safety: the proxy carries at most 64 connections at once, and refuses the next one.
func TestAtMost64ConnectionsAtOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		seen := new(world)
		seen.hold = true

		all := many(66, github, 443)

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)

		go func() { done <- router(seen, io.Discard).Run(ctx, &listed{programs: slices.Clone(all), err: nil}) }()

		synctest.Wait()

		refused := 0

		for _, made := range all {
			_, no := made.became()
			refused += no
		}

		if len(seen.served) != 64 || refused != 2 {
			t.Errorf("the endpoint took %d, and %d were refused", len(seen.served), refused)
		}

		cancel()

		err := <-done
		if err != nil {
			t.Errorf("want no error once the proxy ends, got %v", err)
		}
	})
}

// gaps is Programs that waits a moment before each connection, so that each one ends before the next.
type gaps struct {
	*listed

	gap time.Duration
}

//nolint:ireturn // It has to be Programs for the tests.
func (g gaps) Next(ctx context.Context) (connections.Program, error) {
	time.Sleep(g.gap)
	synctest.Wait()

	return g.listed.Next(ctx)
}

// Safety: at most 64 new connections reach the model proxy in any second.
func TestAtMost64NewModelConnectionsASecond(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		gap  time.Duration
		want int
	}{"at once": {0, 64}, "over more than a second": {20 * time.Millisecond, 70}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				seen := new(world)
				programs := gaps{&listed{programs: many(70, model, 443), err: errGone}, test.gap}

				err := router(seen, io.Discard).Run(t.Context(), programs)
				if !errors.Is(err, errGone) || len(seen.served) != test.want {
					t.Errorf("want %d, got %d and %v", test.want, len(seen.served), err)
				}
			})
		})
	}
}

// A connection that the guest gave up is refused, and a site that can't be opened isn't served.
func TestAConnectionThatCannotBeOpened(t *testing.T) {
	t.Parallel()

	seen := new(world)
	made := []*program{to(model, 443), to(github, 443)}

	for _, one := range made {
		one.broken = true
	}

	err := run(t, seen, io.Discard, made...)
	if !errors.Is(err, errGone) || len(seen.served) != 0 {
		t.Errorf("served %q, and got %v", seen.served, err)
	}

	for _, one := range made {
		if _, refused := one.became(); refused != 1 {
			t.Errorf("%s was refused %d times", one.name, refused)
		}
	}
}

// Safety: however many connections a guest makes, the log gets at most 100 lines of one kind in 10 minutes.
func TestTheLogHasALimit(t *testing.T) {
	t.Parallel()

	all := many(300, "nowhere.test", 80)

	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer

		programs := gaps{&listed{programs: all, err: errGone}, time.Millisecond}
		_ = router(new(world), &log).Run(t.Context(), programs)

		if lines := strings.Count(log.String(), "\n"); lines != 100 {
			t.Errorf("want 100 lines, got %d", lines)
		}
	})
}
