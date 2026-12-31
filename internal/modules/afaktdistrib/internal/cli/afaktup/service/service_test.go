// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/service"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/service/disable"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/service/enable"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func TestService(t *testing.T) {
	t.Parallel()

	const usageErr = "error: usage:"

	for _, test := range []struct {
		args     string
		err      error
		code     int
		out, say string // Parts of the two streams, or nothing.
	}{
		{"enable updater", nil, 0, "", "a note\n"},
		{"enable updater", io.EOF, 1, "", "error: failure: EOF\n"},
		{"enable worker", nil, 1, "", usageErr},
		{"enable", nil, 1, "", usageErr},
		{"disable updater", nil, 0, "", ""},
		{"disable updater", io.EOF, 1, "", "error: failure: EOF\n"},
		{"disable worker", nil, 1, "", usageErr},
		{"disable", nil, 1, "", usageErr},
	} {
		var (
			stdout, stderr strings.Builder
			plain          cli.OutputMode
		)

		cmd := service.NewCmdService(service.Options{
			Enable: enable.Options{
				Stderr: &stderr,
				Run:    func(context.Context) (string, error) { return "a note", test.err },
			},
			Disable: disable.Options{
				Run: func(context.Context) (string, error) { return "", test.err },
			},
		})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs(strings.Fields(test.args))

		code := cli.Exit(cmd.ExecuteContext(t.Context()), &stderr, plain)
		if code != test.code || !fits(&stdout, test.out) || !fits(&stderr, test.say) {
			t.Errorf("%s: exit %d, %q, %q; want %+v", test.args, code, &stdout, &stderr, test)
		}
	}
}

func fits(stream *strings.Builder, part string) bool {
	return strings.Contains(stream.String(), part) && (part == "") == (stream.Len() == 0)
}
