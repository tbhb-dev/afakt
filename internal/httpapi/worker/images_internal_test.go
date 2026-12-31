// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

type memoryFile struct{ *strings.Reader }

func (memoryFile) Close() error { return nil }

// Safety and liveness: a file goes out whole with its size. Once the server stops or the
// caller has left, no more goes out, and the answer is shorter than it says.
func TestImageFileStops(t *testing.T) {
	t.Parallel()

	const content = "the bytes of a file"

	over := make(chan struct{})
	close(over)

	for name, test := range map[string]struct {
		stopping, left chan struct{}
		want           string
	}{
		"goes out":     {nil, nil, content},
		"server stops": {over, nil, ""},
		"caller left":  {nil, over, ""},
	} {
		answer := httptest.NewRecorder()
		file := imageFile{
			part: memoryFile{strings.NewReader(content)}, size: int64(len(content)),
			stopping: test.stopping, left: test.left,
		}

		err := file.VisitGetInstanceImageFileResponse(answer)
		if err != nil || answer.Body.String() != test.want ||
			answer.Header().Get("Content-Length") != strconv.Itoa(len(content)) {
			t.Errorf("%s: %q, %v", name, answer.Body, err)
		}
	}
}
