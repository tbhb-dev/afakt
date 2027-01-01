// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

var errServerAway, errWorkerEnds = errors.New("the server is away"), errors.New("the worker ends")

// asked asks for a token in a boot of ten seconds. answer gets the number of the try.
// A minute after the end, it counts the tries, so that a late one shows.
func asked(
	ctx context.Context, dir string, answer func(context.Context, int) error,
) (handover.Access, int, time.Duration, error) {
	var (
		provider Provider
		instance workloads.Folder
		claim    claimed
		access   handover.Access
		tries    int
	)

	provider.launch, instance.Dir, access.Origin = 10*time.Second, dir, "server"
	start := time.Now()
	given, err := provider.access(ctx, instance, claim,
		func(ctx context.Context) (handover.Access, error) {
			tries++

			return access, answer(ctx, tries)
		}, nil)
	took := time.Since(start)

	time.Sleep(time.Minute)

	return given, tries, took, err
}

func TestAccessAfterServerAway(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		answers := []error{errServerAway, errServerAway, nil}

		given, tries, _, err := asked(t.Context(), t.TempDir(),
			func(_ context.Context, try int) error { return answers[min(try, len(answers))-1] })
		if err != nil || tries != 3 || given.Origin != "server" {
			t.Errorf("%d tries gave %q and %v, want the third to work", tries, given.Origin, err)
		}
	})
}

func TestAccessEndsWithBootTime(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]func(context.Context, int) error{
		"away": func(context.Context, int) error { return errServerAway },
		"silent": func(ctx context.Context, _ int) error {
			<-ctx.Done()

			return context.Cause(ctx)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				_, _, took, err := asked(t.Context(), t.TempDir(), answer)

				fault, _ := faults.Of(err)
				if !errors.Is(err, errNoAccess) || fault.String() != "credential-delivery-breaks" ||
					took != 10*time.Second {
					t.Errorf("ended after %v with %v, want no token after 10s", took, err)
				}
			})
		})
	}
}

// An answer that forbids the boot ends it at once. So does a reason to end that
// arrives during a try, whether the server then answers or not.
func TestAccessEndsAtOnce(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		answer error
		record string // What the worker records during the try. instanceRecord is no reason to end.
	}{
		"refused":         {workloads.RefusalError{Answer: "NotFound"}, instanceRecord},
		"ended":           {workloads.ErrInstanceEnded, instanceRecord},
		"superseded":      {workloads.ErrRunSuperseded, instanceRecord},
		"removed":         {workloads.ErrRemoved, instanceRecord},
		"reason, answer":  {nil, causeRecord},
		"reason, no word": {errServerAway, causeRecord},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				dir := t.TempDir()

				_, tries, took, err := asked(t.Context(), dir, func(context.Context, int) error {
					written := os.WriteFile(filepath.Join(dir, test.record), nil, 0o600)

					return errors.Join(written, test.answer)
				})
				// A reason that comes with no answer is found before the next try, after one wait.
				if !errors.Is(err, errNotDue) || tries != 1 || took > time.Second {
					t.Errorf("%d tries over %v ended with %v, want one try", tries, took, err)
				}
			})
		})
	}
}

func TestAccessStopDuringWait(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancelCause(t.Context())

		time.AfterFunc(3*time.Second, func() { stop(errWorkerEnds) })

		_, _, took, err := asked(ctx, t.TempDir(),
			func(context.Context, int) error { return errServerAway })
		if !errors.Is(err, errWorkerEnds) || took != 3*time.Second {
			t.Errorf("ended after %v with %v, want the stop after 3s", took, err)
		}
	})
}
