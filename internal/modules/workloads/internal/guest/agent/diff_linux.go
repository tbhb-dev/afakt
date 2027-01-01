// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/patch"
)

// What a list of folders in an answer may have. The bytes are those of its JSON,
// and leave room for the rest of a message.
const (
	maxFolders     = 256
	maxFolder      = 4096
	maxFolderBytes = 48 << 10
)

// Diff writes a patch of the workspace to out. It works once no program of the workload runs anymore, because one
// could make root read a file from outside the workspace.
func (g *guest) Diff(
	ctx context.Context, from string, out io.Writer,
) (workloads.GuestDiff, error) {
	var result workloads.GuestDiff

	err := g.Ended()
	if err != nil {
		return result, err
	}

	source := patch.Source{Workspace: g.Workspace, Scratch: g.config.Scratch}

	left, err := source.Write(ctx, from, out)
	if errors.Is(err, patch.ErrBadFrom) {
		return result, failure(workloads.GuestInvalid, "bad_from", err)
	}

	if errors.Is(err, patch.ErrBadHead) {
		return result, failure(workloads.GuestFailedPrecondition, "bad_head", err)
	}

	result.NestedRepositories, result.IgnoredNewFiles = folders(left.Nested), left.Ignored

	return result, err
}

// folders returns the first of the names that fit into an answer, as valid UTF-8.
func folders(names []string) []string {
	fitting := []string{}
	left := maxFolderBytes

	for _, name := range names[:min(len(names), maxFolders)] {
		name = strings.ToValidUTF8(name[:min(len(name), maxFolder)], "\uFFFD")

		quoted, err := json.Marshal(name)
		if left -= len(quoted) + len(","); err != nil || left < 0 {
			break
		}

		fitting = append(fitting, name)
	}

	return fitting
}
