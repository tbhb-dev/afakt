// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
)

// hidden says whether a terminal doesn't show char as it is, such as a line break.
func hidden(char rune) bool { return !unicode.IsPrint(char) }

// Whatever names a guest dials, the log stays within its limit. Each dial has one line
// that a terminal can show, until a last line says that the log is full.
func TestModelLogLines(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var out bytes.Buffer

		limit := rapid.IntRange(len(lastLine), 4000).Draw(run, "limit")
		dialer := newModelDialer(limitedLogger(&out, limit), new(llmproxy.Proxy))
		dialed := rapid.SliceOfN(rapid.OneOf(names(), rapid.String()), 0, 40).Draw(run, "names")
		written := 0

		for _, name := range dialed {
			before := out.Len()
			_, _ = dialer.Dial(t.Context(), name, 1)

			line := out.String()[before:]
			if line != "" {
				written++
			}

			if strings.ContainsFunc(strings.TrimSuffix(line, "\n"), hidden) {
				run.Fatalf("the name %q breaks the line %q", name, line)
			}
		}

		full := strings.HasSuffix(out.String(), lastLine)
		if out.Len() > limit || (written < len(dialed) && !full) ||
			strings.Count(out.String(), lastLine) > 1 {
			run.Fatalf("%d bytes of %d, %d lines for %d dials",
				out.Len(), limit, written, len(dialed))
		}
	})
}

// The file is new and private, takes the lines of a dialer, and never grows past the
// limit.
func TestModelLogFile(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	path := filepath.Join(folder, "ID.model.log")

	log, file, err := newModelLog(folder, "ID")
	if err != nil {
		t.Errorf("make the log: %v", err)

		return
	}

	_, _ = newModelDialer(log, new(llmproxy.Proxy)).Dial(t.Context(), "nas.local", 443)

	first, err := os.ReadFile(path) //nolint:gosec // The test's own file.
	if err != nil || !strings.Contains(string(first), "name=nas.local port=443 reason=") {
		t.Errorf("got %q, %v", first, err)
	}

	name := slog.String("name", strings.Repeat("\x00", 100_000))
	for range 40 {
		log.LogAttrs(t.Context(), slog.LevelWarn, "refused", name)
	}

	info, err := os.Stat(path)
	if err != nil || info.Size() > 10<<20 || info.Size() < 9<<20 || info.Mode().Perm() != 0o600 {
		t.Errorf("got %v, %v", info, err)
	}

	requireOK(t, file.Close())

	// Another workload's log, or a link that somebody left there, stays as it is.
	_, _, err = newModelLog(folder, "ID")
	if !errors.Is(err, os.ErrExist) {
		t.Errorf("a second log at the same place: %v", err)
	}
}
