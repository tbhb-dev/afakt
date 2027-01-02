// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import guestv1 "go.tbhb.dev/afakt/api/guest/v1"

// Ended returns nil once process 1 has run and ended, and otherwise the refusal
// of a call that waits for that. After nil, no program of the workload runs or can
// start anymore: the kernel ends all of a container with its process 1, the
// commands of exec too, and process 1 starts only once. A checkout has ended
// before that.
func (w *Workload) Ended() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch {
	case w.stopped:
		return refused(guestv1.ErrorCodeUnavailable, "shutting_down")
	case w.main == nil: // It can still start.
		return refused(guestv1.ErrorCodeFailedPrecondition, "workspace_not_ready")
	case w.process != nil:
		return refused(guestv1.ErrorCodeFailedPrecondition, "container_running")
	}

	select {
	case <-w.main.ended:
		if w.main.code != nil {
			return nil
		}
	default: // It still starts, or its start failed and it lingers.
	}

	return refused(guestv1.ErrorCodeFailedPrecondition, "container_running")
}
