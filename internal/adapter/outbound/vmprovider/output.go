// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"io"
	"strconv"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// doneFrame ends a guest call that succeeded.
const doneFrame = "done"

var errCut = errors.New("the output stream ended early")

//nolint:cyclop // Decode one case per guest event kind.
func readOutput(conn io.Reader, out, stderr io.Writer, next ...*uint64) (workload.Exit, error) {
	var exit workload.Exit

	for {
		frame, err := rpc.Read(conn)
		if err != nil {
			return exit, errors.Join(errCut, err)
		}

		switch frame.Kind {
		case "exit":
			exit.Code, err = strconv.Atoi(string(frame.Data))

			return exit, errors.Join(err)
		case doneFrame:
			return exit, nil
		case "error":
			if string(frame.Data) == workload.ErrArchiveTooLarge.Error() {
				return exit, workload.ErrArchiveTooLarge
			}

			return exit, errors.Join(workload.Error(frame.Data))
		case "stdout", "archive":
			_, err = out.Write(frame.Data)
		case "stderr":
			_, err = stderr.Write(frame.Data)
		default:
			return exit, workload.ErrUnsupported
		}

		if err != nil {
			return exit, errors.Join(err)
		}

		for _, offset := range next { // Where a replay goes on from.
			*offset = frame.Offset + 1
		}
	}
}
