// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

type memoryFile struct{ *strings.Reader }

func (memoryFile) Close() error { return nil }

// Safety and liveness: a file goes out whole with its size. Once the server stops, the
// caller has left or the records don't have its worker, no more goes out, and the answer
// is shorter than it says. The context that the transfer watches ends after the last byte.
func TestImageFileStops(t *testing.T) {
	t.Parallel()

	const content = "the bytes of a file"

	over := make(chan struct{})
	close(over)

	for name, test := range map[string]struct {
		stopping, left chan struct{}
		worker         error
		want           string
	}{
		"goes out":       {nil, nil, nil, content},
		"server stops":   {over, nil, nil, ""},
		"caller left":    {nil, over, nil, ""},
		"worker removed": {nil, nil, workloads.ErrRemoved, ""},
	} {
		answer := httptest.NewRecorder()
		sent := -1
		file := imageFile{
			part: memoryFile{strings.NewReader(content)}, size: int64(len(content)),
			stopping: test.stopping, left: test.left,
			recorded: func() error { return test.worker },
			release:  func() { sent = answer.Body.Len() },
		}

		err := file.VisitGetInstanceImageFileResponse(answer)
		if err != nil || answer.Body.String() != test.want || sent != len(test.want) ||
			answer.Header().Get("Content-Length") != strconv.Itoa(len(content)) {
			t.Errorf("%s: %q, released after %d bytes, %v", name, answer.Body, sent, err)
		}
	}
}
