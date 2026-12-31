// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package size_test

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/size"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/prsize"
)

func exemptions(name string) string {
	return map[string]string{"PR_SIZE_EXEMPT": "a/**:b"}[name]
}

type limit struct {
	got    prsize.Size
	exempt int
	format string
	over   bool
	note   string
}

func limits() map[string]limit {
	const note = "\nPR_SIZE_EXEMPT leaves out "

	return map[string]limit{
		"at both limits": {
			prsize.Size{Code: 400, Raw: 1500},
			0,
			cmdutil.ModeHuman,
			false,
			"of 1500 lines\n",
		},
		"over code limit": {
			prsize.Size{Code: 401, Raw: 401},
			1,
			cmdutil.ModeHuman,
			true,
			note + "1 file\n",
		},
		"over raw limit": {
			prsize.Size{Code: 0, Raw: 1501},
			12,
			cmdutil.ModeHuman,
			true,
			note + "12 files\n",
		},
		"as JSON": {
			prsize.Size{Code: 1, Raw: 1},
			12,
			cmdutil.ModeJSON,
			false,
			`"pr_size_exempt_files":12,`,
		},
	}
}

func TestLimits(t *testing.T) {
	t.Parallel()

	for name, test := range limits() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			mode := func() (cmdutil.OutputMode, error) {
				return cmdutil.OutputMode{Format: test.format, Agent: false}, nil
			}
			measure := func(_ context.Context, _, base, head string, patterns []string) (prsize.Size, int, error) {
				if base != "main" || head != "topic" ||
					!slices.Equal(patterns, []string{"a/**", "b"}) {
					t.Errorf("measured %s to %s without %q", base, head, patterns)
				}

				return test.got, test.exempt, nil
			}

			cmd := size.NewCmdSize(
				factory.Factory{
					Stdout: &out, Stderr: &out,
					Getenv:   exemptions,
					Version:  "test",
					IDBytes:  nil,
					Load:     nil,
					Changed:  nil,
					Query:    nil,
					Assemble: nil,
					Export:   nil,
					Run:      nil,
					RunTests: nil,
					Refused:  nil, LogRefusal: nil,
				},
				mode,
				measure,
			)
			cmd.SetArgs([]string{"main", "topic"})
			cmd.SetOut(&out)
			cmd.SetErr(&out)

			err := cmd.ExecuteContext(t.Context())
			if (err != nil) != test.over {
				t.Errorf("got error %v, want over the limit: %t", err, test.over)
			}

			if !strings.Contains(out.String(), test.note) {
				t.Errorf("%q is missing in %q", test.note, out.String())
			}
		})
	}
}
