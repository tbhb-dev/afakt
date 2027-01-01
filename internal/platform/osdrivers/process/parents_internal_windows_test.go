// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"os"
	"testing"
)

// Without start times, a process with a dead parent's ID would pass for the parent.
func TestStartTimes(t *testing.T) {
	t.Parallel()

	read := reader()
	child, childRead := read(os.Getpid())
	parent, parentRead := read(child.parent)

	if !childRead || !parentRead || parent.started <= 0 || child.started < parent.started {
		t.Errorf("this process %+v (%t), its parent %+v (%t)", child, childRead, parent, parentRead)
	}
}
