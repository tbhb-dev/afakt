// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cordon_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/cordon"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	name    = "studio"
	firstID = "worker_a"
	which   = "the worker studio (worker_a)"
	done    = "Cordoned " + which + ".\n"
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
