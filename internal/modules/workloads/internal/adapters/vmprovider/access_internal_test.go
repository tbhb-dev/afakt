// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"os"
	"reflect"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

// What the worker writes into the pipe is what the supervisor boots with, and the
// pipe's end then says that the worker is gone. Never: a supervisor that boots
// without the whole document, or a pipe that stays open for one that has gone.
func TestTheDocumentGoesOverThePipe(t *testing.T) {
	t.Parallel()

	given := handover.Access{
		Token: handover.NewToken("made-up-token"), TrustDomain: "prod.example.com",
		TrustBundle: []byte(`{"keys":[]}`), Origin: "https://workload-api.example.test:8444",
	}

	var worker Provider

	supervisors, handle := pipedGuest(t)
	worker.life = spareEnd(t)

	err := worker.give(handle, given)
	if err != nil {
		t.Fatal(err)
	}

	attached, err := fromPipe(supervisors, Client{Remove: false}, newHalt())
	if err != nil || !reflect.DeepEqual(attached.access, given) {
		t.Fatalf("got %v, %v", attached.access, err)
	}

	err = handle.life.Close()
	if err != nil {
		t.Fatal(err)
	}

	<-attached.gone

	// A supervisor that has gone leaves no reader, so the worker closes its end.
	gone, handle := pipedGuest(t)
	worker.life = gone

	err = worker.give(handle, given)
	if err == nil {
		t.Error("the worker doesn't say that the supervisor got nothing")
	}

	_, err = handle.life.WriteString("more")
	if err == nil {
		t.Error("the pipe of a supervisor that has gone is still open")
	}

	// A worker that dies before it writes leaves nothing to boot with.
	supervisors, handle = pipedGuest(t)

	err = handle.life.Close()
	if err != nil {
		t.Fatal(err)
	}

	_, err = fromPipe(supervisors, Client{Remove: false}, newHalt())
	if err == nil {
		t.Error("a supervisor without a document can boot")
	}
}

// pipedGuest is a supervisor that has started: the end of the pipe that it reads,
// and the worker's handle with the other one.
func pipedGuest(t *testing.T) (*os.File, *guest) {
	t.Helper()

	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = read.Close(), write.Close() })

	handle := new(guest)
	handle.life = write

	return read, handle
}

// spareEnd stands for the worker's own copy of the end that the supervisor reads.
func spareEnd(t *testing.T) *os.File {
	t.Helper()

	end, _ := pipedGuest(t)

	return end
}
