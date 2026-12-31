// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import "go.tbhb.dev/afakt/internal/modules/workloads"

// Ended returns nil once process 1 has run and ended, and otherwise the refusal
// of a call that waits for that. After nil, no program of the workload runs or can
// start anymore: the kernel ends all of a container with its process 1, the
// commands of exec too, and process 1 starts only once.
func (w *Workload) Ended() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch {
	case w.stopped:
		return refused(workloads.GuestUnavailable, "shutting_down")
	case w.main == nil: // It can still start.
		return refused(workloads.GuestFailedPrecondition, "workspace_not_ready")
	case w.process != nil:
		return refused(workloads.GuestFailedPrecondition, "container_running")
	}

	select {
	case <-w.main.ended:
		if w.main.code != nil {
			return nil
		}
	default: // It still starts, or its start failed and it lingers.
	}

	return refused(workloads.GuestFailedPrecondition, "container_running")
}
