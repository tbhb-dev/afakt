// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest

import (
	"errors"
	"io"
	"slices"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

var (
	errStreamBroke = errors.New("stream broke")
	errRPCFailed   = errors.New("rpc failed")
)

type fakeEvents struct {
	events []guestclient.Event
	err    error
}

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

func TestDisk(t *testing.T) {
	t.Parallel()

	var boot Boot

	boot.Machine.Disks = []workloads.Disk{
		{Name: "base", Path: "/a/base", ReadOnly: true},
		{Name: "work", Path: "/a/work", ReadOnly: false},
	}

	if got := boot.Disk("work"); got != "/a/work" {
		t.Fatalf("Disk(work) = %q, want /a/work", got)
	}
}

func TestCreateParams(t *testing.T) {
	t.Parallel()

	args, env := []string{"echo", "hi"}, []string{"PATH=/bin"}
	workDir := "/workspace"

	var params guestv1.ContainerCreateParams

	params.Name, params.Disk, params.Digest = "main", "image", "sha256:abc"
	params.User = "1000:1000"
	params.Args, params.ImageEnv, params.WorkingDir = &args, &env, &workDir
	params.Security.Exec.Landlock = guestv1.LandlockRulesNone
	params.Security.Main = &guestv1.TaskSecurity{Landlock: guestv1.LandlockRulesNone}

	got := createParams(params)
	if got.Name != "main" || got.Disk != "image" || got.Digest != "sha256:abc" ||
		got.Args == nil || !slices.Equal(*got.Args, args) ||
		got.Security.Main == nil || got.Security.Main.Landlock != guestclient.LandlockRulesNone {
		t.Fatalf("createParams = %+v", got)
	}
}

func TestReadOutput(t *testing.T) {
	t.Parallel()

	code := 7
	reader := &fakeEvents{
		events: []guestclient.Event{
			{
				Type: guestclient.TaskEventTypeStdout, Data: []byte("out\n"),
				MissedBytes: 0, Code: nil, Lost: false,
			},
			{
				Type: guestclient.TaskEventTypeStderr, Data: []byte("err\n"),
				MissedBytes: 0, Code: nil, Lost: false,
			},
			{
				Type: guestclient.TaskEventTypeTruncated, Data: nil,
				MissedBytes: 4, Code: nil, Lost: false,
			},
			{
				Type: guestclient.TaskEventTypeExit, Data: nil,
				MissedBytes: 0, Code: &code, Lost: false,
			},
		},
		err: nil,
	}

	out, errs, exitCode, err := readOutput(reader)
	if out != "out\n" || errs != "err\n" || exitCode != 7 || err != nil {
		t.Fatalf("got %q %q %d %v", out, errs, exitCode, err)
	}

	out, _, _, err = readOutput(&fakeEvents{events: nil, err: errStreamBroke})
	if out != "" || !errors.Is(err, errStreamBroke) {
		t.Fatalf("out=%q err=%v, want %v", out, err, errStreamBroke)
	}
}

func TestContainerResponses(t *testing.T) {
	t.Parallel()

	if !errors.Is(checkCreated(nil, errRPCFailed), errRPCFailed) ||
		!errors.Is(checkCreated(nil, nil), errContainer) {
		t.Fatal("checkCreated did not reject failures")
	}

	okCreated := new(guestclient.CreateContainerResponse)
	okCreated.JSON200 = new(guestclient.ContainerCreated)

	err := checkCreated(okCreated, nil)
	if err != nil {
		t.Fatalf("checkCreated(ok) = %v", err)
	}

	if !errors.Is(checkStarted(nil, errRPCFailed), errRPCFailed) ||
		!errors.Is(checkStarted(nil, nil), errContainer) {
		t.Fatal("checkStarted did not reject failures")
	}

	okStarted := new(guestclient.StartContainerResponse)
	okStarted.JSON200 = &guestclient.Started{Started: true}

	err = checkStarted(okStarted, nil)
	if err != nil {
		t.Fatalf("checkStarted(ok) = %v", err)
	}
}
