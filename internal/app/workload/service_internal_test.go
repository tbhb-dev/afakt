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

const (
	example  = "example"
	catching = "catch"
	ignoring = "ignore"
	opening  = "open "
)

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
func (c *computer) Open(context.Context) (Boot, string, error) {
	return nil, "", c.step("open", "")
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
	c.steps = append(c.steps, catching)

	return nil, func() { c.steps = append(c.steps, ignoring) }
}

func (*computer) Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	return ctx, func() {}, true
}

func (c *computer) step(name, workloadID string) error {
	c.steps = append(c.steps, name+" "+workloadID)

	return errStep
}

// serviceCall is a call and what it has to do before the host fails.
type serviceCall struct {
	steps []string
	run   func(Service) error
}

// check makes the call twice. Without local workloads, it may not ask for anything.
func (c serviceCall) check(t *testing.T) {
	t.Helper()

	host := &computer{Terminal: nil, steps: nil}
	service := Service{
		Host: host, ModelSocket: nil, Signals: host, Terminal: host, Repository: nil,
		Unavailable: nil,
	}

	err := c.run(service)
	if !errors.Is(err, errStep) || !slices.Equal(host.steps, c.steps) {
		t.Errorf("did %q, want %q: %v", host.steps, c.steps, err)
	}

	host.steps, service.Unavailable = nil, errNone

	err = c.run(service)
	if !errors.Is(err, errNone) || len(host.steps) != 0 {
		t.Errorf("without local workloads: did %q: %v", host.steps, err)
	}
}

// Safety: each call asks the host for the workload that its caller means, and returns
// the host's error. A signal is caught only for as long as a command runs.
func TestService(t *testing.T) {
	t.Parallel()

	command := []string{catching, "enter example", ignoring}

	for _, call := range []serviceCall{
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
		{command, func(s Service) error {
			_, err := s.Exec(t.Context(), example, nil, nil, io.Discard, io.Discard)

			return err
		}},
		{command, func(s Service) error {
			_, err := s.Shell(t.Context(), example, "", nil, io.Discard, io.Discard)

			return err
		}},
	} {
		call.check(t)
	}
}

// The same goes for the calls that start a workload. A worker also has to know that
// its command certainly didn't run.
func TestServiceStarts(t *testing.T) {
	t.Parallel()

	var (
		options workload.LocalOptions
		run     workload.LocalRun
	)

	for _, call := range []serviceCall{
		{[]string{opening}, func(s Service) error {
			_, err := s.Create(t.Context(), options, nil, io.Discard)

			return err
		}},
		{[]string{catching, opening, ignoring}, func(s Service) error {
			_, err := s.Run(t.Context(), run, nil, io.Discard, io.Discard)

			return err
		}},
		{[]string{opening}, func(s Service) error {
			_, code, err := s.RunMain(t.Context(), options, nil, io.Discard, io.Discard)
			if code != UnknownStatus || !errors.Is(err, workload.ErrNotStarted) {
				t.Errorf("the worker's run: %d, %v", code, err)
			}

			return err
		}},
	} {
		call.check(t)
	}
}
