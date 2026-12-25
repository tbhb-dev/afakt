// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"bytes"
	"errors"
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
		drawn, full := rapid.OneOf(names(), rapid.String()), false

		for _, name := range rapid.SliceOfN(drawn, 0, 40).Draw(run, "names") {
			before := out.Len()
			_, _ = dialer.Dial(t.Context(), name, 1)

			line, ended := strings.CutSuffix(out.String()[before:], "\n")
			if ended == full || strings.ContainsFunc(line, hidden) || out.Len() > limit {
				run.Fatalf("%q after %d of %d bytes: got %q", name, before, limit, line)
			}

			full = full || line+"\n" == lastLine
		}
	})
}

// The file is private, never grows past the limit, and never replaces another one.
func TestModelLogFile(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	log, file, err := newModelLog(folder, "ID")
	if err != nil {
		t.Errorf("make the log: %v", err)

		return
	}

	for range 40 {
		log.WarnContext(t.Context(), "refused", "name", strings.Repeat("\x00", 100_000))
	}

	info, err := os.Stat(filepath.Join(folder, "ID.model.log"))
	if err != nil || info.Size() > 10<<20 || info.Size() < 9<<20 || info.Mode().Perm() != 0o600 {
		t.Errorf("got %v, %v", info, err)
	}

	requireOK(t, file.Close())

	_, _, err = newModelLog(folder, "ID")
	if !errors.Is(err, os.ErrExist) {
		t.Errorf("a second log at the same place: %v", err)
	}
}
