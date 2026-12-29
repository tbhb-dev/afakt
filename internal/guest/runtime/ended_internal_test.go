// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package runtime

import (
	"errors"
	"testing"

	"github.com/containerd/containerd/v2/client"

	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

type liveTask struct{ client.Task }

// Property: Ended allows a call only if no program can run anymore.
func TestEnded(t *testing.T) {
	t.Parallel()

	over := make(chan struct{})
	close(over)

	main := func(ended chan struct{}, code *int) *running {
		made := new(running)
		made.ended, made.code = ended, code

		return made
	}

	for name, test := range map[string]struct {
		change func(*Workload)
		reason string
	}{
		"no start yet, or one that failed": {func(*Workload) {}, "workspace_not_ready"},
		"starting, or lingering": {func(w *Workload) {
			w.main = main(make(chan struct{}), nil)
		}, "container_running"},
		"running": {func(w *Workload) {
			w.main, w.process = main(make(chan struct{}), nil), liveTask{nil}
		}, "container_running"},
		"ended, before its report": {func(w *Workload) {
			w.main, w.process = main(over, new(0)), liveTask{nil}
		}, "container_running"},
		"lost": {func(w *Workload) { w.main = main(over, nil) }, "container_running"},
		"shutting down": {func(w *Workload) {
			w.main, w.stopped = main(over, new(0)), true
		}, "shutting_down"},
		"ended": {func(w *Workload) { w.main = main(over, new(3)) }, ""},
	} {
		workload := new(Workload)
		test.change(workload)

		reason := ""

		refusal, _ := errors.AsType[*hostconn.CallError](workload.Ended())
		if refusal != nil {
			reason = refusal.Reason
		}

		if reason != test.reason {
			t.Errorf("%s: %q, want %q", name, reason, test.reason)
		}
	}
}
