// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package label_test

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/label"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

const (
	name    = "studio"
	firstID = "worker_a"
	network = "network"
	home    = "home"
	work    = "work"
	setWork = "studio network=work"
	unset   = "studio network-"
	which   = "the worker studio (worker_a)"
	said    = "Labels that people gave " + which + ": "
)

// held is one worker of the server.
type held struct {
	id, name string
	revision int
	labels   map[string]string
}

func studio(labels map[string]string) *held { return &held{firstID, name, 1, labels} }

// server answers as the real one does: a name or an ID finds a worker, and only its
// current tag changes it.
type server struct {
	workers []*held
	before  []func(*server) // Somebody else, before each change.
	writes  []write         // The changes that the server took.
	sent    int             // Requests for a change.
	reads   []string
}

// write is a change that the server took, and the labels that it met.
type write struct {
	id      string
	met     map[string]string
	changes []workloads.LabelChange
}

func serving(workers ...*held) *server {
	return &server{workers, nil, nil, 0, nil}
}

func (w *held) tag() string { return w.id + ":" + strconv.Itoa(w.revision) }

func (w *held) answer() workers.Worker {
	var found workers.Worker

	found.Id, found.Name = w.id, w.name
	found.Labels = map[string]string{"os": "linux", "architecture": "amd64", "hypervisor": ""}
	maps.Copy(found.Labels, w.labels)

	return found
}

func missing() error { return cli.NewCodeError("worker-not-found", "no such worker") }

func (s *server) Worker(_ context.Context, ref string) (workers.Worker, string, error) {
	s.reads = append(s.reads, ref)

	index := s.find(ref)
	if index < 0 {
		var none workers.Worker

		return none, "", missing()
	}

	return s.workers[index].answer(), s.workers[index].tag(), nil
}

func (s *server) LabelWorker(
	_ context.Context, identifier, tag string, changes []workloads.LabelChange,
) (workers.Worker, error) {
	var none workers.Worker

	s.sent++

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
		return none, cli.NewCodeError("revision-mismatch", "the worker changed")
	}

	one := s.workers[index]

	after, err := domain.ChangeLabels(one.labels, changes)
	if err != nil {
		return none, cli.NewCodeError("invalid-request", err.Error())
	}

	s.writes = append(s.writes, write{one.id, maps.Clone(one.labels), changes})
	one.labels, one.revision = after, one.revision+1

	return one.answer(), nil
}

func (s *server) find(ref string) int {
	return slices.IndexFunc(s.workers, func(w *held) bool { return w.id == ref || w.name == ref })
}

func execute(t *testing.T, stand *server, args ...string) (int, string) {
	t.Helper()

	var output strings.Builder

	cmd := label.NewCmdLabel(label.Options{
		Connect: func() (label.Server, error) { return stand, nil },
	}, label.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(args)
	cmd.SetOut(&output)
	cmd.SetErr(&output)

	var mode cli.OutputMode // Plain text.

	status := cli.Exit(cmd.ExecuteContext(t.Context()), &output, mode)

	return status, output.String()
}

// other sets one label as somebody else does, or removes it for a nil value.
func other(key string, value *string) func(*server) {
	return func(s *server) {
		if len(s.workers) == 0 {
			return
		}

		one := s.workers[0]

		labels := maps.Clone(one.labels)
		if labels == nil {
			labels = map[string]string{}
		}

		if value == nil {
			delete(labels, key)
		} else {
			labels[key] = *value
		}

		one.labels, one.revision = labels, one.revision+1
	}
}

func gone(s *server) { s.workers = nil }

// replaced is a new worker that takes the name of a removed one.
func replaced(s *server) { s.workers = []*held{{"worker_b", name, 1, nil}} }

type labelCase struct {
	name, args string
	start      map[string]string
	before     []func(*server)
	status     int
	output     string
	left       map[string]string
}

func conflict(labels string) string {
	return "error: label-conflict: Somebody else has changed these labels of " + which +
		" meanwhile: " + labels + ". This command changed nothing. Run afakt worker list, " +
		"and then this command again if you still want your change.\n"
}

// aloneCases are changes that nobody else gets in the way of.
func aloneCases() []labelCase {
	atHome := map[string]string{network: home}

	return []labelCase{
		{
			"sets and removes", "studio room=study network- floor=", atHome, nil, 0,
			said + "floor=, room=study\n",
			map[string]string{"floor": "", "room": "study"},
		},
		{
			"by ID", "worker_a network=work", atHome, nil, 0, said + "network=work\n",
			map[string]string{network: work},
		},
		{"removes the last", unset, atHome, nil, 0, said + "none\n", map[string]string{}},
		{
			"an empty value of a missing one", "studio network=", nil, nil, 0, said + "network=\n",
			map[string]string{network: ""},
		},
		{
			"an unknown name", "attic a=b", atHome, nil, 1,
			"error: worker-not-found: no such worker\n", atHome,
		},
	}
}

// besideCases are changes while somebody else changes the worker.
func besideCases() []labelCase {
	atHome := map[string]string{network: home}

	return []labelCase{
		{
			"another key", setWork, atHome,
			[]func(*server){other("room", new("study"))},
			0,
			said + "network=work, room=study\n",
			map[string]string{network: work, "room": "study"},
		},
		{
			"the same key", "studio network=work room=study", atHome,
			[]func(*server){other(network, new("vpn"))},
			1, conflict("network (now vpn)"),
			map[string]string{network: "vpn"},
		},
		{
			"the same value", setWork, atHome,
			[]func(*server){other(network, new(work))},
			0, said + "network=work\n",
			map[string]string{network: work},
		},
		{
			"removed", setWork, atHome,
			[]func(*server){other(network, nil)},
			1,
			conflict("network (now removed)"),
			map[string]string{},
		},
		{
			"removed, as asked", unset, atHome,
			[]func(*server){other(network, nil)},
			0, said + "none\n",
			map[string]string{},
		},
		{
			"made empty", unset, atHome,
			[]func(*server){other(network, new(""))},
			1,
			conflict("network (now empty)"),
			map[string]string{network: ""},
		},
		{
			"made empty out of missing", setWork, nil,
			[]func(*server){other(network, new(""))},
			1, conflict("network (now empty)"),
			map[string]string{network: ""},
		},
		{
			"changes twice", setWork, atHome,
			[]func(*server){other("a", new("1")), other("a", new("2"))},
			1,
			"error: revision-mismatch: the worker changed\n",
			map[string]string{network: home, "a": "2"},
		},
	}
}

// lostCases are changes of a worker that's gone meanwhile. None of them writes.
func lostCases() []labelCase {
	atHome := map[string]string{network: home}
	lost := "error: worker-not-found: Somebody else has removed " + which +
		" meanwhile, so this command changed nothing.\n"

	return []labelCase{
		{"gone", setWork, atHome, []func(*server){gone}, 1, lost, nil},
		{
			"a new worker has the name", setWork, atHome,
			[]func(*server){replaced},
			1, lost, nil,
		},
		{
			"changed, then a new worker", setWork, atHome,
			[]func(*server){other("a", new("1")), replaced},
			1, lost, nil,
		},
		{
			"changed, then gone before the second read", setWork, atHome,
			[]func(*server){func(s *server) { other("a", new("1"))(s); gone(s) }},
			1, lost, nil,
		},
	}
}

// Safety: the command changes only the worker that it found, never overwrites what
// somebody else did to its keys, and keeps what they did to others.
func TestLabel(t *testing.T) {
	t.Parallel()

	for _, test := range slices.Concat(aloneCases(), besideCases(), lostCases()) {
		stand := serving(studio(maps.Clone(test.start)))
		stand.before = test.before

		status, output := execute(t, stand, strings.Fields(test.args)...)
		if status != test.status || output != test.output {
			t.Errorf("%s: %d %q", test.name, status, output)
		}

		if stand.find(firstID) < 0 {
			for _, change := range stand.writes {
				t.Errorf("%s: wrote %v", test.name, change)
			}
		} else if !maps.Equal(stand.workers[0].labels, test.left) {
			t.Errorf("%s: left %v, want %v", test.name, stand.workers[0].labels, test.left)
		}
	}
}

// A call that asks for what's there sends no change.
func TestNothingToChange(t *testing.T) {
	t.Parallel()

	stand := serving(studio(map[string]string{network: home, "empty": ""}))

	status, output := execute(t, stand, name, "network=home", "empty=", "room-")
	if status != 0 || output != said+"empty=, network=home\n" || stand.sent != 0 {
		t.Errorf("%d %q after %d requests", status, output, stand.sent)
	}
}

// Safety: these fail before any request.
func TestLabelUsage(t *testing.T) {
	t.Parallel()

	many := make([]string, 0, domain.MaxUserLabels+2)
	many = append(many, name)

	for number := range domain.MaxUserLabels + 1 {
		many = append(many, "k"+strconv.Itoa(number)+"=")
	}

	for says, args := range map[string][]string{
		"requires at least 2 arg(s)":    {name},
		"neither KEY=VALUE nor KEY-":    {name, "network"},
		"is given twice":                {name, "a=1", "a-"},
		"os belongs to the worker":      {name, "a=1", "os=plan9"},
		"hypervisor belongs to the":     {name, "hypervisor-"},
		"architecture belongs to":       {name, "architecture=x"},
		`"Network=home" isn't a label`:  {name, "Network=home"},
		`"a=b c" isn't a label`:         {name, "a=b c"},
		`"=x" isn't a label`:            {name, "=x"},
		"one call changes 64 labels at": many,
	} {
		stand := serving(studio(nil))

		status, output := execute(t, stand, args...)
		if status != 1 || !strings.HasPrefix(output, "error: usage: ") ||
			!strings.Contains(output, says) || len(stand.reads) != 0 || stand.sent != 0 {
			t.Errorf("%q: %d %q, read %v", args, status, output, stand.reads)
		}
	}
}

// Safety and liveness: over any changes by others, the command looks up the name once,
// writes only to the worker that it found, never over another state of its keys than
// the first or the asked one, and succeeds if nobody touched its keys or the worker.
func TestKeepsOthersChanges(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		values := rapid.SampledFrom([]*string{nil, new(""), new("x"), new("y")})
		keys := rapid.SampledFrom([]string{"a", "b", "c"})
		start := rapid.MapOfN(keys, rapid.SampledFrom([]string{"", "x"}), 0, 3).Draw(run, "start")
		args := []string{name}
		asked := map[string]*string{}

		for _, key := range rapid.SliceOfNDistinct(keys, 1, 2, rapid.ID).Draw(run, "keys") {
			asked[key] = values.Draw(run, "value")

			if asked[key] == nil {
				args = append(args, key+"-")
			} else {
				args = append(args, key+"="+*asked[key])
			}
		}

		stand := serving(studio(maps.Clone(start)))
		touched := false

		for range rapid.IntRange(0, 2).Draw(run, "others") {
			key := keys.Draw(run, "their key")
			_, mine := asked[key]
			touched = touched || mine

			stand.before = append(stand.before, other(key, values.Draw(run, "their value")))
		}

		others := len(stand.before)
		status, output := execute(t, stand, args...)

		if wrong := check(stand, start, asked, status); wrong != "" {
			run.Fatalf("%s: %v: %d %q, wrote %v", wrong, args, status, output, stand.writes)
		}

		if !touched && others < 2 && status != 0 {
			run.Fatalf("no conflict, but %d %q", status, output)
		}
	})
}

// check returns what's wrong after the command, or "".
func check(stand *server, start map[string]string, asked map[string]*string, status int) string {
	for _, change := range stand.writes {
		if change.id != firstID || status != 0 {
			return "wrote to another worker, or failed after it wrote"
		}

		if overwrote(change, start, asked) {
			return "overwrote what somebody else did"
		}
	}

	if status == 0 {
		for key, value := range asked {
			if !has(stand.workers[0].labels, key, value) {
				return "succeeded without the asked state of " + key
			}
		}
	}

	if !readNameOnce(stand.reads) {
		return "looked up the name again"
	}

	return ""
}

func readNameOnce(reads []string) bool {
	return len(reads) > 0 && reads[0] == name && !slices.Contains(reads[1:], name)
}

// has reports whether the labels have this value under key, or none for nil.
func has(labels map[string]string, key string, value *string) bool {
	got, there := labels[key]

	return there == (value != nil) && (value == nil || got == *value)
}

// overwrote reports whether a write was on a key that nobody asked for, or met another
// state of one than at the first read and than the asked one.
func overwrote(change write, start map[string]string, asked map[string]*string) bool {
	return slices.ContainsFunc(change.changes, func(one workloads.LabelChange) bool {
		value, mine := asked[one.Key]

		var first *string

		if was, there := start[one.Key]; there {
			first = &was
		}

		return !mine || !has(change.met, one.Key, first) && !has(change.met, one.Key, value)
	})
}
