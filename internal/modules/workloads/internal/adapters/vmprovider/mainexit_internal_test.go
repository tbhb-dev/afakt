// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

// reportsTo wires rec to a new exit as a session does, and returns the exit with what the
// guest reports the status to.
func reportsTo(t *testing.T, rec *recorder) (mainExit, func(int)) {
	t.Helper()

	exit := newMainExit()
	exit.records = rec

	var config Boot

	config.Exited = exit.report
	rec.watch(&config)

	err := config.Created()
	if err != nil {
		t.Fatal(err)
	}

	config.Ran()

	return exit, config.Exited
}

// An exit code that has come by the end of the session is kept, always.
func TestMainExit(t *testing.T) {
	t.Parallel()

	for code := range 100 {
		provider := managedProvider(t)
		exit, report := reportsTo(t, recorderOf(managedFolder(t, provider, profileOwner)))
		over := make(chan struct{})

		report(code)
		close(over)

		err := exit.keep(over)

		kept := onlyInstance(t, provider).ExitCode
		if err != nil || kept == nil || *kept != code {
			t.Fatalf("exit code %d: kept %v, %v", code, kept, err)
		}
	}

	over := make(chan struct{})
	close(over)

	err := newMainExit().keep(over)
	if err != nil {
		t.Fatalf("without a code: %v", err)
	}
}

// A status that can't be written is written once there's space again. If the machine
// ends first, one last try is left. After that, the status is unknown.
func TestKeepExit(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		spaceAfter, endsAfter time.Duration
		written               bool
	}{
		"room again":       {3 * followDelay, time.Minute, true},
		"space at the end": {time.Minute, time.Minute, true},
		"no space":         {time.Hour, time.Minute, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				provider := managedProvider(t)
				rec := recorderOf(managedFolder(t, provider, profileOwner))

				disk := failingDisk(finishedRecord, atomicfile.Write)
				rec.writer = disk.writer()

				exit, report := reportsTo(t, rec)
				over, done := make(chan struct{}), make(chan error, 1)

				go func() { done <- exit.keep(over) }()

				report(3)
				synctest.Wait() // The first try has failed.

				time.AfterFunc(test.spaceAfter, func() { disk.broken.Store(false) })
				time.Sleep(test.endsAfter)
				synctest.Wait()
				close(over)

				err := <-done

				kept := onlyInstance(t, provider).ExitCode
				if (kept != nil) != test.written || errors.Is(err, errUnrecorded) == test.written {
					t.Errorf("written: %v, want %t, %v", kept, test.written, err)
				}
			})
		})
	}
}
