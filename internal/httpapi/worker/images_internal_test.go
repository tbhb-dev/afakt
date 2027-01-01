// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
)

type memoryFile struct{ *strings.Reader }

func (memoryFile) Close() error { return nil }

// recordOf returns the log of a server that runs serve for a request.
func recordOf(t *testing.T, serve http.HandlerFunc) string {
	t.Helper()

	log, mux := new(apitest.Log), http.NewServeMux()
	mux.Handle("/", serve)
	client := apitest.Serve(t, log.Logger(), mux, httpserver.Options{})

	// A POST, which the client doesn't send again when its answer breaks off.
	request, invalid := http.NewRequestWithContext(t.Context(), http.MethodPost,
		client.URL(), http.NoBody)
	if invalid != nil || request == nil {
		t.Fatal(invalid)

		return ""
	}

	response, broken := client.Do(request)
	if broken == nil && response != nil {
		_ = response.Body.Close()
	}

	return log.String()
}

// Safety and liveness: a file goes out whole with its size. Once the server stops, the
// caller has left or the records don't have its worker, no more goes out, the answer is
// shorter than it says, and the server's record of the request says that it failed. An
// answer starts only with a byte of the file, so the record has no status for none. The
// context that the transfer watches ends after the last byte.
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
		answer.Code = 0 // Until the answer starts.
		sent := -1
		file := imageFile{
			part: memoryFile{strings.NewReader(content)}, size: int64(len(content)),
			stopping: test.stopping, left: test.left,
			recorded: func() error { return test.worker },
			release:  func() { sent = answer.Body.Len() },
		}

		var err error

		record := recordOf(t, func(http.ResponseWriter, *http.Request) {
			err = file.VisitGetInstanceImageFileResponse(answer)
		})
		if strings.Contains(record, "error.type=aborted") == (test.want == content) ||
			(answer.Code == 0) != (test.want == "") {
			t.Errorf("%s: the record is %s", name, record)
		}

		if err != nil || answer.Body.String() != test.want || sent != len(test.want) ||
			answer.Header().Get("Content-Length") != strconv.Itoa(len(content)) {
			t.Errorf("%s: %q, released after %d bytes, %v", name, answer.Body, sent, err)
		}
	}
}
