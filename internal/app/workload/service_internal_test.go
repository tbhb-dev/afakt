// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const example = "example"

var (
	errStep = errors.New("this step failed")
	errNone = errors.New("no local workloads here")
)

// computer is a host that fails with errStep and notes what was asked of it.
type computer struct {
	Terminal

	steps []string
}

//nolint:ireturn // As the interface says.
func (c *computer) Enter(
	_ context.Context, workloadID string, _ time.Duration,
) (port.Guest, error) {
	return nil, c.step("enter", workloadID)
}

func (c *computer) Exited(_ context.Context, workloadID string) (int, bool, error) {
	return 0, false, c.step("exited", workloadID)
}

func (c *computer) View(_ context.Context, workloadID string) (workload.LocalView, error) {
	var view workload.LocalView

	return view, c.step("view", workloadID)
}

func (c *computer) List(context.Context) ([]workload.Local, error) {
	return nil, c.step("list", "")
}

func (c *computer) Delete(_ context.Context, workloadID string) error {
	return c.step("delete", workloadID)
}

func (c *computer) Interrupts() (<-chan os.Signal, func()) {
	c.steps = append(c.steps, "catch")

	return nil, func() { c.steps = append(c.steps, "ignore") }
}

func (c *computer) step(name, workloadID string) error {
	c.steps = append(c.steps, name+" "+workloadID)

	return errStep
}

// Safety: each call asks the host for the workload that its caller means, and returns
// the host's error. A signal is caught only for as long as a command runs. Without local
// workloads, nothing is asked at all.
func TestService(t *testing.T) {
	t.Parallel()

	for _, call := range []struct {
		steps []string
		run   func(Service) error
	}{
		{[]string{"list "}, func(s Service) error {
			_, err := s.List(t.Context())

			return err
		}},
		{[]string{"view example"}, func(s Service) error {
			_, err := s.View(t.Context(), example)

			return err
		}},
		{[]string{"delete example"}, func(s Service) error {
			return s.Delete(t.Context(), example)
		}},
		{[]string{"catch", "enter example", "ignore"}, func(s Service) error {
			_, err := s.Exec(t.Context(), example, nil, nil, io.Discard, io.Discard)

			return err
		}},
		{[]string{"catch", "enter example", "ignore"}, func(s Service) error {
			_, err := s.Shell(t.Context(), example, "", nil, io.Discard, io.Discard)

			return err
		}},
	} {
		host := &computer{Terminal: nil, steps: nil}
		service := Service{Host: host, Signals: host, Terminal: host, Unavailable: nil}

		err := call.run(service)
		if !errors.Is(err, errStep) || !slices.Equal(host.steps, call.steps) {
			t.Errorf("did %q, want %q: %v", host.steps, call.steps, err)
		}

		host.steps, service.Unavailable = nil, errNone

		err = call.run(service)
		if !errors.Is(err, errNone) || len(host.steps) != 0 {
			t.Errorf("without local workloads: did %q: %v", host.steps, err)
		}
	}
}
