// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/patch"
)

// What a list of folders in an answer may have. The bytes are those of its JSON,
// and leave room for the rest of a message.
const (
	maxFolders     = 256
	maxFolder      = 4096
	maxFolderBytes = 48 << 10
)

// workspaceDiff sends a patch of the workspace over a tunnel of the session. It
// works once no program of the workload runs anymore, because one could make root
// read a file from outside the workspace.
func (c Config) workspaceDiff(session *hostconn.Session) func(
	context.Context, guestv1.WorkspaceDiffParams,
) (guestv1.WorkspaceDiffResult, error) {
	source := patch.Source{Workspace: c.Workload.Workspace, Scratch: c.Scratch}

	return func(
		ctx context.Context, params guestv1.WorkspaceDiffParams,
	) (guestv1.WorkspaceDiffResult, error) {
		var (
			result guestv1.WorkspaceDiffResult
			left   patch.Left
		)

		err := c.Workload.Ended()
		if err != nil {
			return result, err //nolint:wrapcheck // The host acts on it as it is.
		}

		status, err := session.Transfer(ctx, params.Tunnel.Id,
			func(ctx context.Context, out io.Writer) error {
				var err error

				left, err = source.Write(ctx, params.From, out)

				return err //nolint:wrapcheck // Its text says what failed.
			})
		if errors.Is(err, patch.ErrBadFrom) {
			return result, failure(guestv1.ErrorCodeInvalidParams, "bad_from", err)
		}

		return guestv1.WorkspaceDiffResult{
			Bytes: status.Bytes, Sha256: status.Sha256,
			NestedRepositories: folders(left.Nested), IgnoredNewFiles: left.Ignored,
		}, err //nolint:wrapcheck // As above.
	}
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
