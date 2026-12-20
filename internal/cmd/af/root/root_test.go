// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/root"
	"go.tbhb.dev/afakt/internal/cmdutil/cmdutiltest"
)

func TestTree(t *testing.T) {
	t.Parallel()

	var f factory.Factory

	cmd, _ := root.NewCmdRoot(f, nil)
	cmdutiltest.CheckTree(t, cmd)
}
