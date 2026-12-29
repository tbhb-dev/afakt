// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package size_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/size"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/prsize"
)

func TestLimits(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		got  prsize.Size
		over bool
	}{
		"at both limits":  {prsize.Size{Code: 400, Raw: 1500}, false},
		"over code limit": {prsize.Size{Code: 401, Raw: 401}, true},
		"over raw limit":  {prsize.Size{Code: 0, Raw: 1501}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			mode := func() (cmdutil.OutputMode, error) {
				return cmdutil.OutputMode{Format: cmdutil.ModeHuman, Agent: false}, nil
			}
			measure := func(_ context.Context, _, base, head string) (prsize.Size, error) {
				if base != "main" || head != "topic" {
					t.Errorf("measured %s to %s", base, head)
				}

				return test.got, nil
			}

			cmd := size.NewCmdSize(
				factory.Factory{
					Stdout:   &out,
					Stderr:   &out,
					Getenv:   os.Getenv,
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

			if out.Len() == 0 {
				t.Error("the size is missing")
			}
		})
	}
}
