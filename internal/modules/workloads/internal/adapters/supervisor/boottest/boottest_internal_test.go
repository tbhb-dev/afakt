// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest

import (
	"errors"
	"io"
	"net/http"
	"testing"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

type fakeEvents []guestclient.Event

type fakeStatus int

func (f fakeStatus) StatusCode() int { return int(f) }
func (*fakeEvents) Close() error     { return nil }

func (f *fakeEvents) Next() (guestclient.Event, error) {
	if len(*f) == 0 {
		return guestclient.Event{}, io.EOF
	}

	next := (*f)[0]
	*f = (*f)[1:]

	return next, nil
}

func TestHelpers(t *testing.T) {
	t.Parallel()

	var boot Boot

	boot.Machine.Disks = []workloads.Disk{{Name: "work", Path: "/a/work", ReadOnly: false}}
	code := 7
	stdout, stderr := guestclient.TaskEventTypeStdout, guestclient.TaskEventTypeStderr
	stream := fakeEvents{
		{Type: stdout, Data: []byte("out\n"), MissedBytes: 0, Code: nil, Lost: false},
		{Type: stderr, Data: []byte("err\n"), MissedBytes: 0, Code: nil, Lost: false},
		{Type: guestclient.TaskEventTypeExit, Data: nil, MissedBytes: 0, Code: &code, Lost: false},
	}

	if boot.Disk("work") != "/a/work" ||
		readOutput(&stream, nil) != `"out\n" "err\n" 7 <nil>` ||
		readOutput(nil, io.EOF) != `"" "" -1 EOF` ||
		!errors.Is(checkStatus(nil, io.EOF), io.EOF) ||
		!errors.Is(checkStatus(fakeStatus(http.StatusBadRequest), nil), errContainer) ||
		checkStatus(fakeStatus(http.StatusOK), nil) != nil {
		t.Fatal("boottest helper mismatch")
	}
}
