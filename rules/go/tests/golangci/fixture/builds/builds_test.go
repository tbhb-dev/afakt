// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package builds_test

import (
	"os"
	"testing"

	"example.com/fixture/builds"
)

func TestPlain(_ *testing.T) {
	builds.Plain()
	os.Remove("external")
}
