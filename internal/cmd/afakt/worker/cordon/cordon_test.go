// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cordon_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/cordon"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	name    = "studio"
	firstID = "worker_a"
	which   = "the worker studio (worker_a)"
	done    = "Cordoned " + which + ".\n"

	// What somebody else does.
	changes, closes, replaces, removes = "change", "close", "replace", "remove"
)

// held is one worker of the server.
type held struct {
	id, name string
	revision int
	closed   bool
}

func (w *held) tag() string { return w.id + ":" + strconv.Itoa(w.revision) }

// server answers as the real one does: a name or an ID finds a worker, and only its
// current tag changes it. Any method that isn't here panics.
type server struct {
	factory.Server

	workers []*held
	before  []func(*server) // Somebody else, before each change.
	reads   []string
}

func missing() error { return cmdutil.NewCodeError("worker-not-found", "no such worker") }

func (s *server) Worker(_ context.Context, ref string) (factory.Worker, string, error) {
	var found factory.Worker

	s.reads = append(s.reads, ref)

	index := s.find(ref)
	if index < 0 {
		return found, "", missing()
	}

	found.Id, found.Name = s.workers[index].id, s.workers[index].name

	return found, s.workers[index].tag(), nil
}

func (s *server) CordonWorker(
	_ context.Context, identifier, tag string, unschedulable bool,
) (factory.Worker, error) {
	var none factory.Worker

	if len(s.before) > 0 {
		next := s.before[0]
		s.before = s.before[1:]
		next(s)
	}

	index := s.find(identifier)

	switch {
	case index < 0:
		return none, missing()
	case s.workers[index].tag() != tag:
		return none, cmdutil.NewCodeError("revision-mismatch", "the worker changed")
	}

	one := s.workers[index]
	if one.closed != unschedulable {
		one.closed, one.revision = unschedulable, one.revision+1
	}

	return none, nil
}

func (s *server) find(ref string) int {
	return slices.IndexFunc(s.workers, func(w *held) bool { return w.id == ref || w.name == ref })
}

// state is what the server has, one text for each worker.
func (s *server) state() []string {
	found := make([]string, 0, len(s.workers))
	for _, one := range s.workers {
		found = append(found, one.id+" "+strconv.FormatBool(one.closed))
	}

	return found
}

func execute(t *testing.T, stand *server, args ...string) (int, string) {
	t.Helper()

	var output strings.Builder

	var deps factory.Factory

	deps.Server = stand
	cmd := cordon.NewCmdCordon(deps, cordon.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(args)
	cmd.SetOut(&output)
	cmd.SetErr(&output)

	var mode cmdutil.OutputMode // Plain text.

	status := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &output, mode)

	return status, output.String()
}

func changed(s *server) { s.workers[0].revision++ }

func gone(s *server) { s.workers = nil }

// closedToo is somebody who closes the worker first.
func closedToo(s *server) {
	changed(s)
	s.workers[0].closed = true
}

// replaced is a new worker that takes the name of a removed one.
func replaced(s *server) { s.workers = []*held{{"worker_b", name, 1, false}} }

// Safety: the command closes the worker that it found by the name, and no other one. It
// tries once more after a change by somebody else.
func TestCordon(t *testing.T) {
	t.Parallel()

	const (
		open   = firstID + " false"
		closed = firstID + " true"
		other  = "worker_b false"
		lost   = "error: worker-not-found: Somebody else has removed " + which +
			" meanwhile, so this command changed nothing.\n"
		twice = "error: revision-mismatch: the worker changed\n"
	)

	for _, test := range []struct {
		title, ref, output, left string
		status                   int
		before                   []func(*server)
	}{
		{"closes", name, done, closed, 0, nil},
		{"by ID", firstID, done, closed, 0, nil},
		{"unknown", "attic", "error: worker-not-found: no such worker\n", open, 1, nil},
		{"changed", name, done, closed, 0, []func(*server){changed}},
		{"closed by somebody else", name, done, closed, 0, []func(*server){closedToo}},
		{"changes twice", name, twice, open, 1, []func(*server){changed, changed}},
		{"gone", name, lost, "", 1, []func(*server){gone}},
		{"name taken", name, lost, other, 1, []func(*server){replaced}},
		{"changed, then taken", name, lost, other, 1, []func(*server){changed, replaced}},
		{
			"changed, then gone before the second read", name, lost, "", 1,
			[]func(*server){func(s *server) { changed(s); gone(s) }},
		},
	} {
		stand := &server{nil, []*held{{firstID, name, 1, false}}, test.before, nil}

		status, output := execute(t, stand, test.ref)
		if status != test.status || output != test.output ||
			strings.Join(stand.state(), ",") != test.left {
			t.Errorf("%s: %d %q, left %q", test.title, status, output, stand.state())
		}

		if slices.Contains(stand.reads[1:], name) {
			t.Errorf("%s: looked up the name again: %q", test.title, stand.reads)
		}
	}
}

// Cordoning a closed worker is no error.
func TestCordonAgain(t *testing.T) {
	t.Parallel()

	stand := &server{nil, []*held{{firstID, name, 1, true}}, nil, nil}

	status, output := execute(t, stand, name)
	if status != 0 || output != done || stand.workers[0].revision != 1 {
		t.Errorf("%d %q at %d", status, output, stand.workers[0].revision)
	}
}

// others are what somebody else can do between a read and a change.
func others() map[string]func(*server) {
	alive := func(change func(*server)) func(*server) {
		return func(s *server) {
			if len(s.workers) > 0 {
				change(s)
			}
		}
	}

	return map[string]func(*server){
		changes: alive(changed), closes: alive(closedToo), replaces: replaced, removes: gone,
	}
}

// Safety and liveness: over any changes by others, the command looks up the name once,
// never changes another worker, and succeeds only if its own is closed then. One change
// by somebody else doesn't stop it, unless the worker is gone.
func TestKeepsToTheID(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		first := &held{firstID, name, 1, false}
		stand := &server{nil, []*held{first}, nil, nil}
		steps := rapid.SliceOfN(rapid.SampledFrom([]string{changes, closes, replaces, removes}),
			0, 3).Draw(run, "others")

		for _, step := range steps {
			stand.before = append(stand.before, others()[step])
		}

		status, output := execute(t, stand, name)
		if wrong := check(stand, first, steps, status); wrong != "" {
			run.Fatalf("%s: %v: %d %q, read %q", wrong, steps, status, output, stand.reads)
		}
	})
}

// check returns what's wrong after the command, or "".
func check(stand *server, first *held, steps []string, status int) string {
	stays := len(steps) < 2 && !slices.Contains(steps, replaces) &&
		!slices.Contains(steps, removes)

	switch {
	case slices.Contains(stand.reads[1:], name):
		return "looked up the name again"
	case slices.Contains(stand.state(), "worker_b true"):
		return "closed the new worker"
	case status == 0 && !first.closed:
		return "succeeded with an open worker"
	case stays && status != 0:
		return "gave up without a reason"
	}

	return ""
}
