// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/root"
	"go.tbhb.dev/afakt/internal/cmdutil/cmdutiltest"
)

const pagesDir = "../../../../docs/src/content/docs/manual/reference/commands/afaktup"

func TestTreeAndPages(t *testing.T) {
	t.Parallel()

	var deps factory.Factory

	cmd := root.NewCmdRoot(deps)
	cmdutiltest.CheckTree(t, cmd)
	cmdutiltest.CheckPages(t, cmd, pagesDir)
}
