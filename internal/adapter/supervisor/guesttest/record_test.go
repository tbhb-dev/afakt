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
	started  = "start"
	ran      = "ran"
	exitCode = "exit 3"
)

var errDisk = errors.New("the disk is full")

// hooks notes what the supervisor tells its host, and what reaches the guest.
func hooks(machine *supervisortest.Machine, events *[]string, record error) {
	machine.Config.Created = func() error {
		*events = append(*events, recorded)

		return record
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

// Safety: the record comes after the container and before its start. Without one of
// the two, the guest never gets a start. One that fails, without an exit, never ran.
func TestRecordBeforeStart(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		create, record, start error
		want                  []string
	}{
		"started":           {nil, nil, nil, []string{created, recorded, started, ran}},
		"no container":      {errDisk, nil, nil, []string{created}},
		"no record":         {nil, errDisk, nil, []string{created, recorded}},
		"the start failing": {nil, nil, errDisk, []string{created, recorded, started}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine := supervisortest.New(t)

				var events []string

				hooks(machine, &events, test.record)

				machine.Calls.ContainerStart = func(
					context.Context, guestv1.ContainerStartParams,
				) (guestv1.ContainerStartResult, error) {
					var none guestv1.ContainerStartResult

					events = append(events, started)

					return none, test.start
				}

				if test.create != nil {
					machine.Calls.ContainerCreate = func(
						context.Context, guestv1.ContainerCreateParams,
					) (guestv1.ContainerCreateResult, error) {
						var none guestv1.ContainerCreateResult

						events = append(events, created)

						return none, test.create
					}
				}

				go machine.Boot(t.Context())

				guest, err := supervisor.Start(t.Context(), machine, machine.Config)
				if guest != nil {
					guest.Close()
				}

				<-machine.Gone

				wanted := errors.Join(test.create, test.record, test.start) == nil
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
		`"exited","code":3,"started_at_ms":1`: {created, recorded, ran, ran, exitCode},
		`"lost"`:                              {created, recorded, ran, ran},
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

		var params guestv1.AttachParams

		params.TaskId = "main"

		_, stream, err := guest.Attach(t.Context(), params)
		if err != nil {
			t.Fatal(err)
		}

		_ = stream.Close()

		synctest.Wait()

		if !slices.Equal(before, []string{created, recorded}) ||
			!slices.Equal(events, []string{created, recorded, ran}) {
			t.Errorf("before the attach %v, then %v", before, events)
		}
	})
}
