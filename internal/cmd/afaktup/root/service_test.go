// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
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
			deps           factory.Factory
			plain          cmdutil.OutputMode
		)

		deps.Stdout, deps.Stderr, deps.Getenv = &stdout, &stderr, func(string) string { return "" }
		deps.EnableUpdater = func(context.Context) (string, error) { return "a note", test.err }
		deps.DisableUpdater = func(context.Context) (string, error) { return "", test.err }

		cmd := root.NewCmdRoot(deps)
		cmd.SetArgs(append([]string{"service"}, strings.Fields(test.args)...))

		code := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &stderr, plain)
		if code != test.code || !fits(&stdout, test.out) || !fits(&stderr, test.say) {
			t.Errorf("%s: exit %d, %q, %q; want %+v", test.args, code, &stdout, &stderr, test)
		}
	}
}

func fits(stream *strings.Builder, part string) bool {
	return strings.Contains(stream.String(), part) && (part == "") == (stream.Len() == 0)
}
