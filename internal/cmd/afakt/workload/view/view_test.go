// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package view_test

import (
	"context"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/view"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

type lost struct {
	factory.LocalWorkloads

	found workload.LocalView
}

func (l lost) View(context.Context, string) (workload.LocalView, error) {
	return l.found, nil
}

// A main process that ended without a saved status has an unknown one.
func TestRunShowsUnknownStatus(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	var (
		opts  view.Options
		found workload.LocalView
	)

	opts.Out, found.State = &out, workload.LocalLost

	err := view.Run(t.Context(), lost{LocalWorkloads: nil, found: found}, opts)
	if err != nil || !strings.Contains(out.String(), "its main process has ended") ||
		!strings.Contains(out.String(), "Exit status: unknown\n") ||
		!strings.Contains(out.String(), "LLM profile: none\n") {
		t.Fatalf("view: %q, %v", out.String(), err)
	}
}

func TestRunShowsSavedProfile(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ record, profile, want string }{
		{"", "claude-code:line\nnext\t\x1b\u202e", `claude-code:line\nnext\t\x1b\u202e`},
		{"spec", "", "unknown"},
		{"exited", "claude-code:primary", "claude-code:primary"},
	} {
		var (
			out   strings.Builder
			opts  view.Options
			found workload.LocalView
		)

		opts.Out, found.State, found.LLMProfile = &out, workload.LocalLost, test.profile

		if test.record != "" {
			found.Damaged = []workload.Damage{{Record: test.record, Reason: "unreadable"}}
		}

		err := view.Run(t.Context(), lost{LocalWorkloads: nil, found: found}, opts)
		if err != nil ||
			!strings.Contains(out.String(), "VM image:    unknown\nLLM profile: "+test.want+"\n") {
			t.Fatalf("view with damaged record %q: %q, %v", test.record, out.String(), err)
		}
	}
}
