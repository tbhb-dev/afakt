// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"testing"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
)

var errStreamFailed = errors.New("stream failed")

type fakeEvents struct {
	events []guestclient.Event
	err    error
}

type fakeStatus int

func (f fakeStatus) StatusCode() int { return int(f) }
func (*fakeEvents) Close() error     { return nil }

func (f *fakeEvents) Next() (guestclient.Event, error) {
	if len(f.events) == 0 {
		if f.err != nil {
			return guestclient.Event{}, f.err
		}

		return guestclient.Event{}, io.EOF
	}

	next := f.events[0]
	f.events = f.events[1:]

	return next, nil
}

func TestHelpers(t *testing.T) {
	t.Parallel()

	var boot Boot

	boot.Machine.Disks = []workloads.Disk{{Name: "work", Path: "/a/work", ReadOnly: false}}
	code := 7
	stdout, stderr := guestclient.TaskEventTypeStdout, guestclient.TaskEventTypeStderr
	stream := fakeEvents{
		events: []guestclient.Event{
			{Type: stdout, Data: []byte("out\n"), MissedBytes: 0, Code: nil, Lost: false},
			{Type: stderr, Data: []byte("err\n"), MissedBytes: 0, Code: nil, Lost: false},
			{
				Type:        guestclient.TaskEventTypeTruncated,
				Data:        nil,
				MissedBytes: 4,
				Code:        nil,
				Lost:        false,
			},
			{
				Type:        guestclient.TaskEventTypeExit,
				Data:        nil,
				MissedBytes: 0,
				Code:        &code,
				Lost:        false,
			},
		},
		err: nil,
	}

	var refused *guestclient.Output

	broken := &fakeEvents{events: nil, err: errStreamFailed}

	if boot.Disk("work") != "/a/work" ||
		readOutput(&stream, nil) != `"out\n" "err\n" 7 <nil>` ||
		readOutput(refused, io.EOF) != `"" "" -1 EOF` ||
		readOutput(nil, nil) != `"" "" -1 <nil>` ||
		readOutput(broken, nil) != `"" "" -1 stream failed` ||
		!errors.Is(checkStatus(nil, io.EOF), io.EOF) ||
		!errors.Is(checkStatus(fakeStatus(http.StatusBadRequest), nil), errContainer) ||
		checkStatus(fakeStatus(http.StatusOK), nil) != nil {
		t.Fatal("boottest helper mismatch")
	}
}

func TestWorkloadID(t *testing.T) {
	t.Parallel()

	host, _, err := bootfiles.New("workload_01boottest")
	if err != nil {
		t.Fatal(err)
	}

	got, err := workloadID(host)
	if err != nil || got != "workload_01boottest" {
		t.Fatalf("workloadID = %q, %v; want workload_01boottest", got, err)
	}

	var empty bootfiles.Identity

	_, err = workloadID(empty)
	if !errors.Is(err, errWorkloadID) {
		t.Fatalf("empty workloadID = %v, want %v", err, errWorkloadID)
	}

	empty.Certificate.Certificate = [][]byte{[]byte("not-der")}

	_, err = workloadID(empty)
	if err == nil {
		t.Fatal("invalid DER certificate succeeded")
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || key == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(err)
	}

	var template x509.Certificate

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	empty.Certificate.Certificate = [][]byte{der}

	_, err = workloadID(empty)
	if !errors.Is(err, errWorkloadID) {
		t.Fatalf("certificate without URI = %v, want %v", err, errWorkloadID)
	}
}
