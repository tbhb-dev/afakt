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
		took := rapid.SampledFrom([]time.Duration{
			0, time.Second, limit + time.Second, time.Hour, 6 * time.Hour,
		}).Draw(run, "download")
		how := rapid.SampledFrom([]string{"", fail, interrupt}).Draw(run, "end")
		installs := rapid.Bool().Draw(run, "install")
		before := host.saved

		var (
			err       error
			unbounded []string
		)

		synctest.Test(t, func(t *testing.T) {
			unbounded, err = aroundDownload(t.Context(), host, took, how, installs)
		})

		wrong := judge(host, before, how, installs, err)
		if len(unbounded) > 0 || wrong != "" {
			run.Fatalf("%s %v: wrong steps %q, %+v", wrong, err, unbounded, host)
		}
	})
}

// judge says what's wrong with how a run ended, after a download that ended how.
func judge(host *host, before release.Record, how string, installs bool, err error) string {
	switch worked := how == ""; {
	case !host.tidy() || !slices.Contains(host.calls, download):
		return "no tidy download"
	case (err == nil) != worked || (host.current == newest) != worked:
		return "wrong end"
	case how == interrupt && !installs && !errors.Is(err, context.Canceled):
		return "another error than the interrupt"
	case !remembered(host, before, how, installs):
		return "wrong record"
	}

	return ""
}

// remembered reports whether the record is right. A run that works clears it, an
// update remembers its failure, and nothing else changes it.
func remembered(host *host, before release.Record, how string, installs bool) bool {
	switch {
	case how == "":
		return host.saved.Error == ""
	case how == fail && !installs:
		return host.saved.Failures == 1 && host.saved.Error != ""
	}

	return host.saved == before
}

// aroundDownload runs an install or an update whose download takes this long, and then
// ends how. It returns the steps that had the wrong limit.
func aroundDownload(
	whole context.Context, host *host, took time.Duration, how string, installs bool,
) ([]string, error) {
	ctx, cancel := context.WithCancel(whole)
	defer cancel()

	if how != "" {
		host.failAt = download
	}

	if how == interrupt {
		host.stop = cancel
	}

	var wrong []string

	host.note = func(step context.Context, name string) {
		deadline, limited := step.Deadline()

		switch {
		case name == download:
			if limited {
				wrong = append(wrong, "a limit on the download")
			}

			time.Sleep(took)
		case !limited || step.Err() != nil || time.Until(deadline) > limit:
			wrong = append(wrong, name)
		}
	}

	var err error

	if installs {
		_, err = on(host).Install(ctx)
	} else {
		_, err = on(host).Update(ctx)
	}

	return wrong, err
}
