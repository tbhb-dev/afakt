// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerreport

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

func TestRecovery(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var lines strings.Builder

		start := time.Now()
		log := slog.New(slog.NewTextHandler(&lines, nil))
		failures := []error{os.ErrInvalid, os.ErrInvalid, os.ErrPermission}

		open := func(context.Context) (*Identity, error) {
			if len(failures) == 0 {
				return &Identity{ID: "mine", Run: 1, Close: nil}, nil
			}

			err := failures[0]
			failures = failures[1:]

			return nil, err
		}

		got := Acquire(t.Context(), log, open)
		text := lines.String()

		if got == nil || time.Since(start) != 30*time.Second ||
			strings.Count(text, "state=unresolved") != 2 ||
			!strings.Contains(text, "id=mine run=1") || strings.Count(text, "state=ended") != 1 {
			t.Fatalf("after %s: %s", time.Since(start), text)
		}
	})
}

func TestSend(t *testing.T) {
	t.Parallel()

	const amd64 = "amd64"

	rapid.Check(t, func(trial *rapid.T) {
		var want worker.Report

		want.ID, want.Name, want.Version = "mine", "alpha", "dev"
		want.Run, want.Sequence = rapid.IntRange(1, 1<<53-1).Draw(trial, "run"), 1
		identity := &Identity{ID: want.ID, Run: want.Run, Close: nil}

		for _, test := range []struct {
			platform, system, arch, hypervisor string
			err                                error
			line                               string
		}{
			{"darwin_arm64", "macos", "arm64", "vz", nil, "INFO msg=\"server acknowledged"},
			{"darwin_amd64", "macos", amd64, "vz", os.ErrInvalid, os.ErrInvalid.Error()},
			{"linux_amd64", "linux", amd64, "cloud-hypervisor", os.ErrClosed, os.ErrClosed.Error()},
			{"linux_arm64", "linux", "arm64", "", worker.ErrNameInUse, "another worker has this name"},
			{"windows_amd64", "windows", amd64, "", nil, "INFO msg=\"server acknowledged"},
		} {
			var lines strings.Builder

			want.OS, want.Architecture, want.Hypervisor = test.system, test.arch, test.hypervisor
			calls := 0
			startup := Startup{
				Name: want.Name, Version: want.Version, Platform: test.platform,
				Post: func(_ context.Context, got worker.Report) error {
					calls++

					if got != want {
						trial.Fatalf("got %+v, want %+v", got, want)
					}

					return test.err
				},
			}
			startup.Send(t.Context(), slog.New(slog.NewTextHandler(&lines, nil)), identity)

			text := lines.String()
			if calls != 1 || strings.Count(text, "\n") != 1 || !strings.Contains(text, test.line) ||
				(test.err != nil) != strings.Contains(text, "level=WARN") ||
				errors.Is(test.err, worker.ErrNameInUse) != strings.Contains(text, "--name") {
				trial.Fatalf("%s: %d calls, %s", test.platform, calls, text)
			}
		}
	})
}

func TestStopDuringSend(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var lines strings.Builder

		var startup Startup

		startup.Post = func(ctx context.Context, _ worker.Report) error {
			<-ctx.Done()

			return ctx.Err()
		}

		ctx, cancel := context.WithCancel(t.Context())
		go startup.Send(ctx, slog.New(slog.NewTextHandler(&lines, nil)), new(Identity))

		synctest.Wait()
		cancel()
		synctest.Wait()

		if lines.Len() != 0 {
			t.Errorf("during stop: %s", &lines)
		}
	})
}
