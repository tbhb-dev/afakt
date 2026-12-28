// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/release"
)

// limit bounds each part of a command that isn't a download.
const limit = 10 * time.Minute

// However long a download takes and however it ends, only it runs without a limit.
// Each other step, also after it, has a limit that hasn't passed. Only an interrupt
// leaves a failed download unremembered.
func TestLimitAroundDownload(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		host := newHost("v1", "v1")
		host.saved.Error = broken // An install that works clears it, also after a download.
		before := host.saved
		took := rapid.SampledFrom([]time.Duration{
			0, time.Second, limit + time.Second, time.Hour, 6 * time.Hour,
		}).Draw(run, "download")
		how := rapid.SampledFrom([]string{"", fail, interrupt}).Draw(run, "end")
		installs := rapid.Bool().Draw(run, "install")

		var (
			err       error
			unbounded []string
		)

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if how != "" {
				host.failAt = download
			}

			if how == interrupt {
				host.stop = cancel
			}

			host.note = func(step context.Context, name string) {
				deadline, limited := step.Deadline()

				switch {
				case name == download:
					if limited {
						unbounded = append(unbounded, "a limit on the download")
					}

					time.Sleep(took)
				case !limited || step.Err() != nil || time.Until(deadline) > limit:
					unbounded = append(unbounded, name)
				}
			}

			if installs {
				_, err = on(host).Install(ctx)
			} else {
				_, err = on(host).Update(ctx)
			}
		})

		if len(unbounded) > 0 || !host.tidy() || !slices.Contains(host.calls, download) ||
			(err == nil) != (how == "") || (host.current == newest) != (how == "") {
			run.Fatalf("%v: wrong steps %q, %+v", err, unbounded, host)
		}

		if how == interrupt && (!errors.Is(err, context.Canceled) && !installs ||
			host.saved != before) {
			run.Fatalf("interrupted: %v, saved %+v", err, host.saved)
		}

		if how == fail && !installs && (host.saved.Failures != 1 || host.saved.Error == "") ||
			how == "" && host.saved.Error != (release.Record{}).Error {
			run.Fatalf("%v: saved %+v", err, host.saved)
		}
	})
}
