// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/containerd/containerd/v2/client"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/agent"
)

// Delete deletes a container of a checkout. Nothing is there to delete.
func (*machine) Delete(context.Context, ...client.DeleteOpts) error { return nil }

// How the host sends a bundle of 4 bytes.
const (
	wholeBundle  = "whole"
	oneShort     = "one byte short"
	oneMore      = "one byte more"
	goneEarly    = "its streams close before the end"
	stopsWaiting = "it stops waiting"
)

// What the host hears of a checkout, and of the container.start after it.
const (
	succeeded = "done"
	blocked   = "checkout_blocked"
)

// A checkout over the real streams: the guest gets the bundle and its end, and
// the host the exit status, or a reason. No failed one lets process 1 start.
func TestCheckoutStreams(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ name, answer, start string }{
		{wholeBundle, succeeded, "started:true"},
		{oneShort, "bundle_too_short", blocked},
		{oneMore, "bundle_too_long", blocked},
		{goneEarly, "bundle_too_short", blocked},
		{stopsWaiting, "no answer", blocked},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			answer, started := checkoutStreams(t, test.name)
			if answer != test.answer || !strings.Contains(started, test.start) {
				t.Errorf("answer %s, start %s", answer, started)
			}
		})
	}
}

// checkoutStreams runs one checkout, and then a container.start. It returns the
// reason of the first, and the answer to the second.
func checkoutStreams(t *testing.T, name string) (string, string) {
	t.Helper()

	guest := signIn(t, func(config *agent.Config, _ *guestconn.Config) {
		config.Workload.Workspace = t.TempDir()
	})
	guest.script = "exec cat >/dev/null"
	_ = guest.create(t, nil)

	streams := guest.OpenExec("co")

	t.Cleanup(func() { _ = streams.Close() })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	//nolint:exhaustruct_v5 // The required fields.
	params := guestv1.WorkspaceCheckoutParams{
		Id: "co", Format: guestv1.ObjectFormatSha1, Commit: strings.Repeat("a", 40), Size: 4,
		Tunnel: streams.Tunnel,
	}
	answered := make(chan error, 1)

	go func() { answered <- guest.Call(ctx, "workspace.checkout", params, nil) }()

	send(t, name, streams, cancel)

	exit := make(chan *int, 1)

	go func() { exit <- exitStatus(streams) }()

	reason := reasonOf(<-answered)

	if name == wholeBundle && <-exit == nil {
		t.Error("no exit status")
	}

	return reason, startMain(t, guest)
}

func reasonOf(err error) string {
	var refusal *guestconn.GuestError

	switch {
	case errors.As(err, &refusal):
		return refusal.Data.Reason
	case err != nil:
		return "no answer"
	default:
		return succeeded
	}
}

// startMain makes container.start once the checkout has ended, which a canceled
// one may not have when its caller stops waiting.
func startMain(t *testing.T, guest *machine) string {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		//nolint:exhaustruct_v5 // Without streams.
		started := guest.ask(t, "container.start", guestv1.ContainerStartParams{Name: main})
		if !strings.Contains(started, "checkout_running") || time.Now().After(deadline) {
			return started
		}
	}
}

// send sends the bundle on the input stream, as the case says.
func send(t *testing.T, name string, streams *guestconn.Exec, cancel context.CancelFunc) {
	t.Helper()

	data := map[string]string{oneShort: "bun", oneMore: "bundle"[:5]}[name]
	if data == "" {
		data = "bund"
	}

	_, err := streams.Write([]byte(data))
	if err != nil && name != oneMore {
		t.Error(err)
	}

	switch name {
	case goneEarly:
		_ = streams.Close()
	case stopsWaiting:
		cancel()
	default:
		_ = streams.CloseWrite() // It fails if the guest has ended the checkout.
	}
}

// exitStatus reads a checkout's output, and returns its exit code, or nil.
func exitStatus(streams *guestconn.Exec) *int {
	for {
		frame, err := streams.ReadFrame()
		if errors.Is(err, io.EOF) || err != nil {
			return nil
		}

		if frame.Status.Type == guestv1.ExecStatusTypeExit {
			return frame.Status.Code
		}
	}
}
