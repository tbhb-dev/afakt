// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/check"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func TestCheck(t *testing.T) {
	t.Parallel()

	first := release.Status{Current: "", Updater: "", Newest: "v2", Update: true}
	latest := release.Status{Current: "v2", Updater: "v2", Newest: "v2", Update: false}

	inJSON := []string{"--json"}

	for _, test := range []struct {
		status   release.Status
		err      error
		args     []string
		format   string
		code     int
		out, say string
	}{
		{first, nil, nil, "", 100, "afakt    not installed\nafaktup  not installed\nnewest   v2\n", ""},
		// An installed afaktup expects exactly this from a newer one.
		{first, nil, inJSON, "", 100, `{"schema_version":"v1","current":"","updater":"",` +
			`"newest":"v2","update":true}` + "\n", ""},
		{latest, nil, nil, "", 0, "afakt    v2\nafaktup  v2\nnewest   v2\n", ""},
		{latest, nil, inJSON, "", 0, `{"schema_version":"v1","current":"v2","updater":"v2",` +
			`"newest":"v2","update":false}` + "\n", ""},
		{first, io.EOF, nil, "", 1, "", "error: failure: EOF\n"},
		{first, io.EOF, inJSON, "", 1, "", `"message":"EOF"`},
		{first, io.EOF, nil, "json", 1, "", `"message":"EOF"`},
		{first, nil, []string{"--format=x"}, "", 1, "", "error: usage:"},
	} {
		var (
			stdout, stderr strings.Builder
			plain          cli.OutputMode
		)

		cmd, _ := check.NewCmdCheck(check.Options{
			Stdout: &stdout,
			Getenv: func(key string) string {
				if key == "AFAKT_OUTPUT" {
					return test.format
				}

				return ""
			},
			Run: func(context.Context) (release.Status, error) {
				return test.status, errors.Join(test.err)
			},
		})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(append([]string{}, test.args...))

		code := cli.Exit(cmd.ExecuteContext(t.Context()), &stderr, plain)
		if code != test.code || stdout.String() != test.out ||
			!strings.Contains(stderr.String(), test.say) ||
			(test.say == "") != (stderr.Len() == 0) {
			t.Errorf("%+v: exit %d, %q, %q", test, code, &stdout, &stderr)
		}
	}
}
