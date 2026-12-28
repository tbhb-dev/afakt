// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	tryProfile   = "claude-code:try"
	workerName   = "alpha"
	startCommand = "true"
)

// starter is a computer that boots workloads, and notes the steps. One of them can fail.
type starter struct {
	computer

	fails    string
	err      error
	free     uint64
	start    Start
	attached Attached
	booting  func() // Called in the middle of the boot of a run.
}

func newStarter(fails string) *starter {
	var made starter

	made.fails, made.err, made.free = fails, errStep, workload.MinFreeSpace
	made.booting = func() {}

	return &made
}

//nolint:ireturn // As the interface says.
func (s *starter) Open(context.Context) (Boot, string, error) {
	return s, "/link.sock", s.pass("open")
}

func (s *starter) Check(_ context.Context, path string) error { return s.pass("check " + path) }

func (s *starter) Prepare(context.Context) (Disk, error) {
	return Disk{Free: s.free, Template: "/assets/workspace.ext4"}, s.pass("prepare")
}

func (s *starter) Resolve(_ context.Context, image string) (string, error) {
	return "resolved " + image, s.pass("resolve")
}

//nolint:ireturn // As the interface says.
func (s *starter) Launch(_ context.Context, start Start) (port.Guest, error) {
	s.start = start

	return nil, s.pass("launch")
}

//nolint:ireturn // As the interface says.
func (s *starter) Run(_ context.Context, start Start) (Attached, error) {
	s.start = start
	s.booting()

	return s.attached, s.pass("run")
}

func (s *starter) Bundle(
	context.Context, string,
) (workload.BundleInfo, io.ReadCloser, error) {
	return testBundle(0), io.NopCloser(strings.NewReader("")), s.pass("bundle")
}

func (*starter) Interrupts() (<-chan os.Signal, func()) { return nil, func() {} }

func (s *starter) Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	launching, cancel := context.WithCancel(ctx)
	if s.fails == "hangup" {
		s.booting = cancel
	}

	return launching, cancel, true
}

func (s *starter) service() Service {
	return Service{
		Host: s, ModelSocket: s, Signals: s, Terminal: s, Repository: s, Unavailable: nil,
	}
}

func (s *starter) pass(step string) error {
	s.steps = append(s.steps, step)
	if step == s.fails {
		return s.err
	}

	return nil
}

// startOf returns what the options of the tests below have to become.
func startOf(workloadID string) Start {
	var want Start

	want.Profile, want.Spec.ImageRef = tryProfile, "resolved alpine"
	want.Spec.Command = []string{startCommand}
	want.Spec.Labels = map[string]string{workloadLabel: workloadID}

	return want
}

func startOptions() workload.LocalOptions {
	var opts workload.LocalOptions

	opts.Image, opts.LLMProfile, opts.Worker = "alpine", tryProfile, workerName

	return opts
}

// A start gets what its options say. The addresses are a copy.
func TestStart(t *testing.T) {
	t.Parallel()

	target := netip.MustParseAddrPort("10.0.0.5:5432")

	for _, allowed := range [][]netip.AddrPort{nil, {target}} {
		host, opts := newStarter(""), startOptions()
		opts.AllowPrivate = slices.Clone(allowed)

		workloadID, err := host.service().
			Create(t.Context(), opts, []string{startCommand}, io.Discard)

		clear(opts.AllowPrivate)

		want := startOf(workloadID)
		want.Spec.AllowPrivate = allowed

		if err != nil || workloadID == "" || !reflect.DeepEqual(host.start, want) {
			t.Errorf("%q started %+v, want %+v: %v", workloadID, host.start, want, err)
		}
	}
}

// Only a worker's run always removes its workload, and has the worker's name.
func TestRunMainStart(t *testing.T) {
	t.Parallel()

	host := newStarter("run")

	workloadID, _, err := host.service().
		RunMain(t.Context(), startOptions(), []string{startCommand}, io.Discard, io.Discard)
	want := startOf(workloadID)
	want.Remove, want.Worker = true, workerName

	if !errors.Is(err, errStep) || !errors.Is(err, workload.ErrNotStarted) || workloadID == "" ||
		!reflect.DeepEqual(host.start, want) {
		t.Errorf("%q started %+v, want %+v: %v", workloadID, host.start, want, err)
	}
}

// The error of a failed start that left files has the command that deletes them, and
// the disk that may be the cause.
func TestCreateReportsFilesLeft(t *testing.T) {
	t.Parallel()

	var opts workload.LocalOptions

	host := newStarter("launch")
	host.err = errors.Join(workload.ErrStopped, workload.ErrFilesLeft)

	_, err := host.service().Create(t.Context(), opts, nil, io.Discard)
	remedy := "'afakt workload delete --local " + host.start.Spec.Labels[workloadLabel] + "'"

	if said := fmt.Sprint(err); !errors.Is(err, workload.ErrStopped) ||
		!strings.Contains(said, "or check /assets/workspace.ext4: ") ||
		!strings.Contains(said, remedy) {
		t.Fatalf("create: %v", err)
	}
}
