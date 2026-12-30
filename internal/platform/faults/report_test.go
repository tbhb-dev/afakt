// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/platform/faults"
)

// logTo returns a reporter that writes to out, without the attributes in dropped.
func logTo(out *strings.Builder, dropped ...string) faults.LogReporter {
	var opts slog.HandlerOptions

	opts.ReplaceAttr = func(_ []string, attr slog.Attr) slog.Attr {
		if slices.Contains(dropped, attr.Key) {
			return slog.Attr{} //nolint:exhaustruct_v5 // The zero value drops it.
		}

		return attr
	}

	return faults.LogReporter{Log: slog.New(slog.NewTextHandler(out, &opts))}
}

func TestLogReporter(t *testing.T) {
	t.Parallel()

	const format = "level=%s msg=fault fault=image-download-slow subject=ghcr.io state=%s " +
		"since=2026-12-24T00:00:00.000Z tries=2 last_error=\"connection reset\" source=vmimage.resolve\n"

	start := time.Date(2026, time.December, 24, 0, 0, 0, 0, time.UTC)

	for state, level := range map[faults.State]string{
		faults.Handling: "WARN", faults.Unresolved: "ERROR", faults.Ended: "INFO",
	} {
		var out strings.Builder

		logTo(&out, slog.TimeKey).Report(t.Context(), faults.Report{
			Fault:     faults.ImageDownloadSlow,
			Subject:   registry,
			State:     state,
			Since:     start,
			Tries:     2,
			LastError: "connection reset",
			Source:    operation,
		})

		want := fmt.Sprintf(format, level, state)
		if out.String() != want {
			t.Errorf("got %q, want %q", out.String(), want)
		}
	}
}

// Two registries have the same fault, so each has its own reports.
func TestSubjects(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out strings.Builder

		reporter := logTo(&out, "time", "level", "msg", "fault", "since", "last_error", "source")
		other := faults.Wrap(faults.ImageRegistryUnreachable, "docker.io", errRefused)
		tries := 0

		err := faults.Retry(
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
