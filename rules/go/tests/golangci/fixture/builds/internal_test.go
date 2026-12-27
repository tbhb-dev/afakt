// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package builds

import (
	"os"
	"testing"
)

func TestInternal(_ *testing.T) {
	onlyTested()
	os.Remove("internal")
}
