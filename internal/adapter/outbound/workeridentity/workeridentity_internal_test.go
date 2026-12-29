// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workeridentity

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

func TestRestarts(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		folder, previous, run := t.TempDir(), "", 0
		failures := rapid.SliceOfN(rapid.Bool(), 2, 12).Draw(trial, "failed writes")

		denied := &os.PathError{Op: "write", Path: ".new", Err: os.ErrPermission}
		writes := map[bool]func(string, []byte) error{
			false: atomicfile.Replace,
			true:  func(string, []byte) error { return denied },
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		for _, fail := range append(failures, false) {
			got, err := open(ctx, slog.Default(), folder, writes[fail])

			if fail != errors.Is(err, os.ErrPermission) || fail != (got == nil) {
				trial.Fatalf("failure %t: %+v, %v", fail, got, err)
			}

			if got == nil {
				continue
			}

			run++
			if got.Run != run || (run > 1 && previous != got.ID) || got.Close() != nil {
				trial.Fatalf("after %s, want run %d: %+v", previous, run, got)
			}

			previous = got.ID
		}
	})
}

func TestBroken(t *testing.T) {
	t.Parallel()

	const valid = "worker_01jzzzzzzzzzzzzzzzzzzzzzzz"

	folder := t.TempDir()
	path := filepath.Join(folder, "worker.json")

	for _, bad := range []string{
		"", "{", `{"id":"01jzzzzzzzzzzzzzzzzzzzzzzz","run":1}`,
		`{"id":"project_01jzzzzzzzzzzzzzzzzzzzzzzz","run":1}`,
		`{"id":"` + valid + `","run":0}`, `{"id":"` + valid + `","run":9007199254740991}`,
		`{"id":"` + valid + `","run":9007199254740992}`, `{"id":"` + valid + `","run":1,"run":2}`,
	} {
		err := os.WriteFile(path, []byte(bad), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		got, err := Open(t.Context(), slog.Default(), folder)
		after, readErr := atomicfile.Read(path)

		if got != nil || err == nil || !strings.Contains(err.Error(), "worker.json") ||
			readErr != nil || string(after) != bad {
			t.Fatalf("after %q: %+v, %v, file %q, %v", bad, got, err, after, readErr)
		}
	}
}

func TestWait(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		var lines strings.Builder

		log := slog.New(slog.NewTextHandler(&lines, nil))

		first, err := Open(t.Context(), log, folder)
		if err != nil || first == nil {
			t.Fatal(err)

			return
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		got, err := Open(ctx, log, folder)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("canceled: %+v, %v", got, err)
		}

		time.AfterFunc(time.Second, func() { _ = first.Close() })

		second, err := Open(t.Context(), log, folder)
		if err != nil || second == nil || second.ID != first.ID || second.Run != 2 ||
			strings.Count(lines.String(), "\n") != 2 || second.Close() != nil {
			t.Fatalf("second: %+v, %v, %s", second, err, &lines)
		}
	})
}

func TestRenameFailure(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	for _, temp := range []string{".first", ".second"} {
		_, err := open(t.Context(), slog.Default(), folder, func(path string, _ []byte) error {
			return os.Rename(filepath.Join(folder, temp), path)
		})
		if !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), temp) {
			t.Fatalf("rename from %s: %v", temp, err)
		}
	}
}
