// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/modules/workloads/internal/app:app_test --test_arg=-rapid.seed=SEED

// answer is what the server does with one report: how long it takes, and what it
// answers.
type answer struct {
	after time.Duration
	err   error
}

// held is the one report that the server has open for an ID. A newer report with
// the same ID ends it, also one from a copy of the worker's folder.
type held struct {
	mu   sync.Mutex
	wake chan struct{}
}

func (h *held) replace() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.wake != nil {
		close(h.wake)
	}

	h.wake = make(chan struct{})

	return h.wake
}

// The platforms of a worker that takes launches, and of one that takes none.
const onMac, onLinux = "darwin_arm64", "linux_amd64"

// server stands in for the afakt server. Each report takes the next answer of the
// script. After the last one, the server stays silent. It's also the worker's
// identity, and notes when the worker closes it.
type server struct {
	script []answer
	shared *held // Nil if no other worker has this ID.
	start  time.Time

	// controls are the control numbers of the next answers without an error.
	controls []int64

	broken  int    // The reports for which the memory can't be read.
	busy    []bool // Whether the slot is busy at each report. After the last, it's free.
	reports []workloads.Report
	began   []time.Duration
	open    int
	overlap bool  // Two reports were open at once.
	closed  []int // The reports that were open at each close of the identity.
}

func (s *server) Report(ctx context.Context, report workloads.Report) (workloads.Answer, error) {
	var none workloads.Answer

	s.reports, s.began = append(s.reports, report), append(s.began, time.Since(s.start))
	s.open++
	s.overlap = s.overlap || s.open > 1

	defer func() { s.open-- }()

	var woken <-chan struct{}
	if s.shared != nil {
		woken = s.shared.replace()
	}

	next := answer{after: 1000 * time.Hour, err: nil}
	if len(s.script) > 0 {
		next, s.script = s.script[0], s.script[1:]
	}

	select {
	case <-time.After(next.after):
		if next.err == nil && len(s.controls) > 0 {
			none.Control, s.controls = s.controls[0], s.controls[1:]
		}

		return none, next.err
	case <-woken:
		return none, nil
	case <-ctx.Done():
		return none, ctx.Err()
	}
}

// serving returns a server with this script.
func serving(script ...answer) *server {
	stand := new(server)
	stand.script = script

	return stand
}

const workerID, workerName, devVersion = "mine", "alpha", "dev"

const memory, reserved = 16 << 30, 6 << 30

// TotalMemory is the computer of the worker. It fails as often as broken says.
func (s *server) TotalMemory() (uint64, error) {
	if s.broken > 0 {
		s.broken--

		return 0, errors.ErrUnsupported
	}

	return memory, nil
}

// Busy takes the next state of the slot.
func (s *server) Busy(context.Context) bool {
	if len(s.busy) == 0 {
		return false
	}

	busy := s.busy[0]
	s.busy = s.busy[1:]

	return busy
}

// reporter is a worker that has its identity at once, and reports to s.
func (s *server) reporter() Reporter {
	return Reporter{
		Name:       workerName,
		Version:    devVersion,
		Platform:   onMac,
		Computer:   s,
		Hypervisor: hypervisorOf(onMac),
		Faults:     faultNames{},
		Sender:     s,
		Folders:    noFolders{Taking: nil},
		Ends:       newStandIn(),
		Reserve:    workloads.WorkerResources{CPUs: 0, MemoryBytes: reserved, Workloads: 0},
		Busy:       s.Busy,
		Open: func(context.Context) (*Identity, error) {
			return &Identity{ID: workerID, Run: 7, Renew: nil, Close: func() error {
				s.closed = append(s.closed, s.open)

				return nil
			}}, nil
		},
	}
}

// reportFor runs a worker against s for this long, and returns the lines of its
// log about reports.
func reportFor(t *testing.T, stand *server, length time.Duration) string {
	t.Helper()

	var lines strings.Builder

	stand.start = time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), length)

	defer cancel()

	stand.reporter().Run(ctx, slog.New(slog.NewTextHandler(&lines, nil)))

	if took := time.Since(stand.start); took != length {
		t.Errorf("stopped after %s, want %s", took, length)
	}

	own, reports, _ := strings.Cut(lines.String(), "\n")
	if !strings.Contains(own, "worker identity") {
		t.Errorf("first line: %s", own)
	}

	return reports
}

func TestRecovery(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var lines strings.Builder

		start := time.Now()
		log := slog.New(slog.NewTextHandler(&lines, nil))
		failures := []error{os.ErrInvalid, os.ErrInvalid, os.ErrPermission}

		open := func(context.Context) (*Identity, error) {
			if len(failures) == 0 {
				return &Identity{ID: workerID, Run: 1, Renew: nil, Close: nil}, nil
			}

			err := failures[0]
			failures = failures[1:]

			return nil, err
		}

		var reporter Reporter

		reporter.Faults = faultNames{}
		got := reporter.acquire(t.Context(), log, open)
		text := lines.String()

		if got == nil || time.Since(start) != 30*time.Second ||
			strings.Count(text, "state=unresolved") != 2 ||
			!strings.Contains(text, "id=mine run=1") || strings.Count(text, "state=ended") != 1 {
			t.Fatalf("after %s: %s", time.Since(start), text)
		}
	})
}

func TestDescribe(t *testing.T) {
	t.Parallel()

	const amd64 = "amd64"

	rapid.Check(t, func(trial *rapid.T) {
		var want workloads.Report

		want.ID, want.Name, want.Version = workerID, workerName, devVersion
		want.Run = rapid.Int64Range(1, 1<<53-1).Draw(trial, "run")
		identity := &Identity{ID: want.ID, Run: want.Run, Renew: nil, Close: nil}
		want.Capacity.CPUs, want.Capacity.Workloads = runtime.NumCPU(), 1
		want.OverheadMemoryBytes = 512 << 20

		for _, test := range []struct{ platform, system, arch, hypervisor string }{
			{onMac, "macos", "arm64", "vz"},
			{"darwin_amd64", "macos", amd64, "vz"},
			{onLinux, "linux", amd64, "cloud-hypervisor"},
			{"linux_arm64", "linux", "arm64", ""},
		} {
			want.OS, want.Architecture, want.Hypervisor = test.system, test.arch, test.hypervisor
			reporter := Reporter{
				Name: want.Name, Version: want.Version, Platform: test.platform,
				Open: nil, Computer: nil, Sender: nil, Folders: nil, Ends: nil, Busy: nil,
				Hypervisor: hypervisorOf(test.platform), Faults: nil,
				Reserve: workloads.WorkerResources{CPUs: 0, MemoryBytes: 0, Workloads: 0},
			}

			if got := reporter.describe(identity); !reflect.DeepEqual(got, want) {
				trial.Fatalf("%s: got %+v, want %+v", test.platform, got, want)
			}
		}
	})
}

// Safety and liveness: the next report starts ten seconds after the one before
// it began, or at once if that one was held as long. After an error, it starts
// ten seconds after the error.
func TestPace(t *testing.T) {
	t.Parallel()

	const second = time.Second

	for name, test := range map[string]struct {
		script []answer
		want   []time.Duration
	}{
		"at once": {
			[]answer{{0, nil}, {0, nil}, {0, nil}},
			[]time.Duration{0, 10 * second, 20 * second, 30 * second},
		},
		"held": {
			[]answer{{10 * second, nil}, {10 * second, nil}, {12 * second, nil}},
			[]time.Duration{0, 10 * second, 20 * second, 32 * second},
		},
		"held for less": {[]answer{{3 * second, nil}}, []time.Duration{0, 10 * second}},
		"errors": {
			[]answer{{0, os.ErrInvalid}, {3 * second, os.ErrInvalid}, {15 * second, os.ErrInvalid}},
			[]time.Duration{0, 10 * second, 23 * second, 48 * second},
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			stand := serving(test.script...)
			reportFor(t, stand, 55*time.Second)

			if !slices.Equal(stand.began, test.want) || stand.overlap {
				t.Errorf("%s: reports began at %v, want %v", name, stand.began, test.want)
			}
		})
	}
}

// Liveness: after an answer with something new, such as a stop, the next report
// goes at once, so that the next one reaches the worker too. Safety: an answer
// with nothing new doesn't speed up the reports.
func TestPaceAfterNews(t *testing.T) {
	t.Parallel()

	const second = time.Second

	synctest.Test(t, func(t *testing.T) {
		stand := serving(answer{3 * second, nil}, answer{3 * second, nil}, answer{3 * second, nil})
		stand.controls = []int64{1, 2, 2}
		reportFor(t, stand, 25*second)

		if want := []time.Duration{
			0,
			3 * second,
			6 * second,
			16 * second,
		}; !slices.Equal(
			stand.began,
			want,
		) {
			t.Errorf("reports began at %v, want %v", stand.began, want)
		}
	})
}

// Safety: the log has a line for the first accepted report, one for each change
// of the error, and one for the recovery. A name in use says what to do. The name
// is free only after somebody removes the other worker, or when that one reports
// another name.
func TestLines(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stand := serving([]answer{
			{0, nil},
			{0, nil},
			{0, os.ErrInvalid},
			{0, os.ErrInvalid},
			{0, os.ErrPermission},
			{0, os.ErrInvalid},
			{0, nil},
			{0, workloads.ErrNameInUse},
			{0, workloads.ErrNameInUse},
			{0, nil},
			{0, nil},
		}...)
		text := reportFor(t, stand, 3*time.Minute)

		const accepted = `level=INFO msg="server acknowledged worker report"`

		invalid := `level=WARN msg="worker report failed" error="invalid argument"`
		want := []string{
			accepted, invalid,
			`level=WARN msg="worker report failed" error="permission denied"`,
			invalid, accepted,
			`level=WARN msg="another worker has this name. Restart with a different --name, ` +
				`or if that worker is gone for good, run: afakt worker remove NAME"`,
			accepted,
		}

		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		if len(lines) != len(want) || len(stand.reports) != 12 {
			t.Fatalf("%d reports, %s", len(stand.reports), text)
		}

		for i, line := range lines {
			if !strings.HasSuffix(line, want[i]) {
				t.Errorf("line %d: %s, want %s", i, line, want[i])
			}
		}
	})
}

// Safety and liveness: while the memory can't be read, the worker sends nothing
// and logs that once. It tries again every ten seconds, and then reports what it
// measured.
func TestMeasure(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		broken := rapid.IntRange(1, 6).Draw(trial, "broken")

		var (
			stand = serving(answer{0, nil})
			text  string
		)

		stand.broken = broken

		synctest.Test(t, func(t *testing.T) {
			text = reportFor(t, stand, time.Duration(broken)*10*time.Second+time.Second)
		})

		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		want := []time.Duration{time.Duration(broken) * 10 * time.Second}

		if !slices.Equal(stand.began, want) || len(lines) != 2 ||
			!strings.Contains(lines[0], `error="read the total memory: unsupported operation"`) ||
			!strings.Contains(lines[1], "server acknowledged worker report") {
			trial.Fatalf("reports at %v, want %v: %s", stand.began, want, text)
		}

		got := stand.reports[0]
		if got.Sequence != 1 || got.Capacity.MemoryBytes != memory ||
			got.Allocatable.MemoryBytes != memory-reserved ||
			got.Allocatable.CPUs != runtime.NumCPU() || got.Allocatable.Workloads != 1 {
			trial.Fatalf("reported %+v", got)
		}
	})
}

// expected is what a worker does with this script until it stops: when its
// reports begin, and how many lines its log gets.
func expected(script []answer, stop time.Duration) ([]time.Duration, int) {
	var (
		began []time.Duration
		said  *string
		lines int
		now   time.Duration
	)

	for index := 0; now < stop; index++ {
		began = append(began, now)

		if index == len(script) || now+script[index].after > stop {
			break
		}

		end := now + script[index].after
		outcome, next := "", max(end, now+10*time.Second)

		if script[index].err != nil {
			outcome, next = script[index].err.Error(), end+10*time.Second
		}

		if said == nil || *said != outcome {
			said, lines = &outcome, lines+1
		}

		now = next
	}

	return began, lines
}

// Safety and liveness, over any order of quick answers, held ones and errors, and
// a stop at any time: one report is open at a time, each attempt has the next
// sequence, the attempts keep their pace, no error ends them, the log has a line
// for each change, and the identity closes only after the last report.
func TestHistory(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		script := rapid.SliceOfN(rapid.Custom(func(draw *rapid.T) answer {
			after := rapid.OneOf(
				rapid.Just(0), rapid.Just(10_000), rapid.IntRange(0, 20_000),
			).Draw(draw, "ms")
			err := rapid.SampledFrom([]error{
				nil, nil, os.ErrInvalid, os.ErrPermission, workloads.ErrNameInUse,
			}).Draw(draw, "error")

			return answer{time.Duration(after) * time.Millisecond, err}
		}), 0, 20).Draw(trial, "script")
		// Half a millisecond off, so that the stop never meets an answer.
		stop := time.Duration(rapid.IntRange(0, 300_000).Draw(trial, "stop"))*time.Millisecond +
			time.Millisecond/2

		var (
			stand = serving(script...)
			text  string
		)

		synctest.Test(t, func(t *testing.T) { text = reportFor(t, stand, stop) })

		want, lines := expected(script, stop)
		if !slices.Equal(stand.began, want) || strings.Count(text, "\n") != lines {
			trial.Fatalf("reports at %v, want %v; %d lines, got %s", stand.began, want, lines, text)
		}

		for i, report := range stand.reports {
			if report.Sequence != i+1 || report.ID != workerID || report.Run != 7 {
				trial.Fatalf("report %d: %+v", i, report)
			}
		}

		if stand.overlap || !slices.Equal(stand.closed, []int{0}) {
			trial.Fatalf("overlap %t, closed with these open: %v", stand.overlap, stand.closed)
		}
	})
}

// Safety: two workers with one ID, from a copied folder, end each other's held
// reports. Each still starts its reports ten seconds apart.
func TestCopiedWorker(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		later := time.Duration(rapid.IntRange(1, 9999).Draw(trial, "ms")) * time.Millisecond
		script := slices.Repeat([]answer{{10 * time.Second, nil}}, 8)

		var shared held

		first, second := serving(script...), serving(script...)
		first.shared, second.shared = &shared, &shared

		synctest.Test(t, func(t *testing.T) {
			var group sync.WaitGroup

			group.Go(func() { reportFor(t, first, time.Minute) })
			time.Sleep(later)
			group.Go(func() { reportFor(t, second, time.Minute) })
			group.Wait()
		})

		for _, stand := range []*server{first, second} {
			for i := 1; i < len(stand.began); i++ {
				if stand.began[i]-stand.began[i-1] < 10*time.Second {
					trial.Fatalf("reports at %v", stand.began)
				}
			}

			if len(stand.began) < 6 {
				trial.Fatalf("reports at %v", stand.began)
			}
		}
	})
}

// Safety: a stop sends nothing more and logs nothing, during a report, during a
// wait, and before there's an identity.
func TestStop(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		during := serving()
		if text := reportFor(t, during, time.Second); text != "" {
			t.Errorf("during a report: %s", text)
		}

		waiting := serving(answer{0, os.ErrInvalid})
		if text := reportFor(t, waiting, time.Second); strings.Count(text, "\n") != 1 {
			t.Errorf("during a wait: %s", text)
		}

		for _, stand := range []*server{during, waiting} {
			if len(stand.reports) != 1 || !slices.Equal(stand.closed, []int{0}) {
				t.Errorf("%d reports, closed with these open: %v", len(stand.reports), stand.closed)
			}
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		never := serving()
		reporter := never.reporter()
		reporter.Open = func(context.Context) (*Identity, error) {
			return nil, errors.ErrUnsupported
		}
		reporter.Run(ctx, slog.New(slog.DiscardHandler))

		if len(never.reports) != 0 {
			t.Errorf("without an identity: %v", never.reports)
		}
	})
}

// Safety: each report of a worker on a Mac says whether the slot is busy right then, so it
// never says Ready while it is. A worker on Linux keeps its own reason.
func TestBusy(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		busy := rapid.SliceOfN(rapid.Bool(), 1, 8).Draw(trial, "busy")
		platform := rapid.SampledFrom([]string{onMac, onLinux}).
			Draw(trial, "platform")
		script := make([]answer, len(busy))
		stand := serving(script...)
		stand.busy = slices.Clone(busy)

		synctest.Test(t, func(t *testing.T) {
			reporter := stand.reporter()
			reporter.Platform, stand.start = platform, time.Now()
			reporter.Hypervisor = hypervisorOf(platform)

			ctx, cancel := context.WithTimeout(t.Context(),
				time.Duration(len(busy)-1)*10*time.Second+time.Second)
			defer cancel()

			reporter.Run(ctx, slog.New(slog.DiscardHandler))
		})

		got, want := make([]string, 0, len(busy)), make([]string, 0, len(busy))

		for _, report := range stand.reports {
			got = append(got, report.NotReadyReason)
		}

		for _, held := range busy {
			switch {
			case platform == onLinux:
				want = append(want, "TakesNoLaunchesYet")
			case held:
				want = append(want, "LegacyWorkloadBusy")
			default:
				want = append(want, "")
			}
		}

		if !slices.Equal(got, want) {
			trial.Fatalf("reported %q, want %q", got, want)
		}
	})
}
