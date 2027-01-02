// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"testing"
	"time"
)

// A full patch arrives in time at 512 kbit/s, with a quarter of that time to spare.
func TestPatchReadLimitCoversFullPatch(t *testing.T) {
	t.Parallel()

	const bytesASecond = 64_000

	needed := patchLimit * time.Second / bytesASecond
	if least := needed + needed/4; patchReadLimit < least {
		t.Errorf("a patch gets %v, want at least %v", patchReadLimit, least)
	}
}
