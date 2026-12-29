// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/adapter/supervisor/supervisortest"
)

const (
	recorded = "record"
	created  = "create"
	ran      = "ran"
	exitCode = "exit 3"
)

var errDisk = errors.New("the disk is full")

// hooks notes what the supervisor tells its host, and what reaches the guest.
func hooks(machine *supervisortest.Machine, events *[]string, creating error) {
	machine.Config.Creating = func() error {
		*events = append(*events, recorded)

		return creating
	}
	machine.Config.Ran = func() { *events = append(*events, ran) }
	machine.Config.Exited = func(code int) {
		*events = append(*events, "exit "+strconv.Itoa(code))
	}
	create := machine.Calls.ContainerCreate
	machine.Calls.ContainerCreate = func(
		ctx context.Context, params guestv1.ContainerCreateParams,
	) (guestv1.ContainerCreateResult, error) {
		*events = append(*events, created)

		return create(ctx, params)
	}
}

// Safety: the record of the creation comes before the container, and without it,
// the guest never creates one. A start that fails, without an exit, never ran.
func TestRecordBeforeContainer(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		record, start error
		want          []string
	}{
		"started":           {nil, nil, []string{recorded, created, ran}},
		"no record":         {errDisk, nil, []string{recorded}},
		"the start failing": {nil, errDisk, []string{recorded, created}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine := supervisortest.New(t)

				var events []string

				hooks(machine, &events, test.record)

				if test.start != nil {
					machine.Calls.ContainerStart = func(
						context.Context, guestv1.ContainerStartParams,
					) (guestv1.ContainerStartResult, error) {
						var none guestv1.ContainerStartResult

						return none, test.start
					}
				}

				go machine.Boot(t.Context())

				guest, err := supervisor.Start(t.Context(), machine, machine.Config)
				if guest != nil {
					guest.Close()
				}

				<-machine.Gone

				wanted := errors.Join(test.record, test.start) == nil
				if (err == nil) != wanted || !slices.Equal(events, test.want) ||
					test.record != nil && !errors.Is(err, errDisk) {
					t.Errorf("%v: %v", events, err)
				}
			})
		})
	}
}

// The exit of the main process counts as its start too, before the host hears the
// code. The guest's times never reach the host.
func TestExitCountsAsRan(t *testing.T) {
	t.Parallel()

	for ending, want := range map[string][]string{
		`"exited","code":3,"started_at_ms":1`: {recorded, created, ran, ran, exitCode},
		`"lost"`:                              {recorded, created, ran, ran},
	} {
		synctest.Test(t, func(t *testing.T) {
			machine := supervisortest.New(t)

			var events []string

			hooks(machine, &events, nil)

			guest, session := machine.Connect(t)

			err := session.Send([]byte(`{"jsonrpc":"2.0","method":"container.exited",` +
				`"params":{"name":"main","finished_at_ms":1,"request_id":"` +
				<-machine.Started + `","reason":` + ending + `}}`))

			synctest.Wait()
			guest.Close()

			if err != nil || !slices.Equal(events, want) {
				t.Errorf("%s: %v, %v", ending, events, err)
			}
		})
	}
}

// With a client that attaches, the start counts once the guest has answered it.
func TestRanOnAttach(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := supervisortest.New(t)
		machine.Config.OnAttach = func() bool { return true }

		var events []string

		hooks(machine, &events, nil)

		guest, _ := machine.Connect(t)

		synctest.Wait()

		before := slices.Clone(events)

		//nolint:exhaustruct_v5 // only the task
		_, stream, err := guest.Attach(t.Context(), guestv1.AttachParams{TaskId: "main"})
		if err != nil {
			t.Fatal(err)
		}

		_ = stream.Close()

		synctest.Wait()

		if !slices.Equal(before, []string{recorded, created}) ||
			!slices.Equal(events, []string{recorded, created, ran}) {
			t.Errorf("before the attach %v, then %v", before, events)
		}
	})
}
