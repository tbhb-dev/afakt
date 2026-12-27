// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lintpackages_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	lintpackages "go.tbhb.dev/afakt/internal/cmd/lint-packages/lint-packages"
)

var errClosed = errors.New("closed")

type closed struct{}

func (closed) Write([]byte) (int, error) { return 0, errClosed }

func TestCommand(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	getenv := func(name string) string {
		return map[string]string{"BUILD_WORKSPACE_DIRECTORY": folder}[name]
	}

	var stdout, stderr strings.Builder

	// Outside a repository, it can't read the change.
	status := lintpackages.Main(t.Context(), []string{"HEAD"}, getenv, &stdout, &stderr)
	if status != 0 || stdout.String() != "all\n" ||
		!strings.Contains(stderr.String(), "every package") {
		t.Errorf("status %d, %q, %q", status, stdout.String(), stderr.String())
	}

	for name, test := range map[string]struct {
		args []string
		out  io.Writer
	}{"no base": {nil, io.Discard}, "no output": {[]string{"HEAD"}, closed{}}} {
		if got := lintpackages.Main(
			t.Context(),
			test.args,
			getenv,
			test.out,
			io.Discard,
		); got != 2 {
			t.Errorf("%s: status %d", name, got)
		}
	}
}
