// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package uncordon_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/uncordon"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

const (
	oldTag = "old"
	newTag = "new"
	read   = "read studio"           // The first request of each command.
	try    = "uncordon worker_a old" // Its first try.
)

// server has one worker, whose tag each change needs.
type server struct {
	tags  []string // The tags of the reads, one after another.
	want  string   // The tag that the change needs. Without one, the worker is gone.
	asked []string
}

func (s *server) Worker(_ context.Context, ref string) (workers.Worker, string, error) {
	var found workers.Worker

	found.Id, found.Name = "worker_a", "studio"
	tag := s.tags[0]
	s.tags = s.tags[1:]
	s.asked = append(s.asked, "read "+ref)

	return found, tag, nil
}

func (s *server) CordonWorker(
	_ context.Context, identifier, tag string, unschedulable bool,
) (workers.Worker, error) {
	var none workers.Worker

	word := "uncordon "
	if unschedulable {
		word = "cordon "
	}

	s.asked = append(s.asked, word+identifier+" "+tag)

	if s.want == "" {
		return none, cli.NewCodeError("worker-not-found", "no such worker")
	}

	if tag != s.want {
		return none, cli.NewCodeError("revision-mismatch", "the worker changed")
	}

	return none, nil
}

// Safety and liveness: after a change by somebody else, the command opens the same ID.
func TestUncordon(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		output string
		status int
		want   string
		tags   []string
		asked  []string
	}{
		{
			"error: worker-not-found: Somebody else has removed the worker studio (worker_a)" +
				" meanwhile, so this command changed nothing.\n", 1, "",
			[]string{oldTag},
			[]string{read, try},
		},
		{
			"Uncordoned the worker studio (worker_a).\n", 0, newTag,
			[]string{oldTag, newTag},
			[]string{read, try, "read worker_a", "uncordon worker_a new"},
		},
		{
			"error: revision-mismatch: the worker changed\n", 1, newTag,
			[]string{oldTag, "older"},
			[]string{
				read, try, "read worker_a", "uncordon worker_a older",
			},
		},
	} {
		stand := &server{test.tags, test.want, nil}

		var output strings.Builder

		cmd := uncordon.NewCmdUncordon(uncordon.Options{
			Connect: func() (uncordon.Server, error) { return stand, nil },
		}, uncordon.Run)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs([]string{"studio"})
		cmd.SetOut(&output)

		var mode cli.OutputMode // Plain text.

		status := cli.Exit(cmd.ExecuteContext(t.Context()), &output, mode)
		if status != test.status || output.String() != test.output ||
			!slices.Equal(stand.asked, test.asked) {
			t.Errorf("%d %q after %q", status, output.String(), stand.asked)
		}
	}
}
