// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

var errMode = errors.New("no such format")

func mode(format string, err error) func() (cli.OutputMode, error) {
	return func() (cli.OutputMode, error) {
		return cli.OutputMode{Format: format, Agent: false}, err
	}
}

func TestNewCmdVersion(t *testing.T) {
	t.Parallel()

	const bare, object = "v1.2.3\n", `{"schema_version":"v1","version":"v1.2.3"}` + "\n"

	for _, test := range []struct {
		name   string
		mode   func() (cli.OutputMode, error)
		args   []string
		stdout string
		usage  bool
	}{
		{"without a mode", nil, nil, bare, false},
		{"human mode", mode(cli.ModeHuman, nil), nil, bare, false},
		{"plain mode", mode(cli.ModePlain, nil), nil, bare, false},
		{"JSON", mode(cli.ModeJSON, nil), nil, object, false},
		{"a wrong format", mode("", errMode), nil, "", true},
		{"an argument", nil, []string{"extra"}, "", true},
	} {
		var stdout strings.Builder

		p := environment(nil)
		p.Stdout, p.Version = &stdout, "v1.2.3"

		cmd := cli.NewCmdVersion("af", p, test.mode)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(append([]string{}, test.args...))

		err := cmd.ExecuteContext(t.Context())

		_, usage := errors.AsType[*cli.FlagError](err)
		if usage != test.usage || (err != nil) != test.usage || stdout.String() != test.stdout {
			t.Errorf("%s: wrote %q, %v", test.name, stdout.String(), err)
		}

		if cmd.Use != "version" || cmd.Short != "Print the af version" {
			t.Errorf("%s: Use %q, Short %q", test.name, cmd.Use, cmd.Short)
		}
	}
}

func TestNewCmdVersionWriteError(t *testing.T) {
	t.Parallel()

	p := environment(nil)
	p.Stdout = failingWriter{}

	for _, chosen := range []func() (cli.OutputMode, error){nil, mode(cli.ModeJSON, nil)} {
		cmd := cli.NewCmdVersion("afakt", p, chosen)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs([]string{})

		err := cmd.ExecuteContext(t.Context())
		if !errors.Is(err, errPlain) || !strings.HasPrefix(err.Error(), "write version: ") {
			t.Errorf("got %v", err)
		}
	}
}
