// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package retry_test

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

// logTo returns a reporter that writes to out, without the attributes in dropped.
func logTo(out *strings.Builder, dropped ...string) faults.LogReporter {
	var opts slog.HandlerOptions

	opts.ReplaceAttr = func(_ []string, attr slog.Attr) slog.Attr {
		if slices.Contains(dropped, attr.Key) {
			var drop slog.Attr

			return drop
		}

		return attr
	}

	return faults.LogReporter{Log: slog.New(slog.NewTextHandler(out, &opts))}
}

// Two registries have the same failure mode, so each has its own reports.
func TestSubjects(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out strings.Builder

		reporter := logTo(&out, "time", "level", "msg", "fault", "since", "last_error", "source")
		other := faults.Wrap(imageRegistryUnreachable(), "docker.io", errRefused)
		tries := 0

		err := retry.Retry(
			t.Context(),
			options(reporter, 3, limit),
			replay([]error{errUnreachable, other, nil}, &tries),
		)

		const want = "subject=ghcr.io state=handling tries=1\n" + "subject=docker.io state=handling tries=2\n" +
			"subject=ghcr.io state=ended tries=3\n" + "subject=docker.io state=ended tries=3\n"
		if err != nil || out.String() != want {
			t.Errorf("got %v and %q, want %q", err, out.String(), want)
		}
	})
}
