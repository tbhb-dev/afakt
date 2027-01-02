// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
)

const checkoutCommit = "0123456789012345678901234567890123456789"

// checkoutParams is a checkout that the host sends.
func checkoutParams(tunnel guestv1.ExecTunnel) guestv1.WorkspaceCheckoutParams {
	return guestv1.WorkspaceCheckoutParams{
		UnderscoreMeta: nil, Id: "co", Format: guestv1.ObjectFormatSha1,
		Commit: checkoutCommit, Size: 1, Tunnel: tunnel,
	}
}

// The host refuses what the guest would, and sends none of it.
func TestCheckoutRefused(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		good := checkoutParams(guestv1.ExecTunnel{Id: "a", InputId: "b", Offset: nil})

		for name, change := range map[string]func(*guestv1.WorkspaceCheckoutParams){
			"size 0":       func(p *guestv1.WorkspaceCheckoutParams) { p.Size = 0 },
			"size too big": func(p *guestv1.WorkspaceCheckoutParams) { p.Size = 512<<20 + 1 },
			"short commit": func(p *guestv1.WorkspaceCheckoutParams) { p.Commit = p.Commit[1:] },
			"sha256":       func(p *guestv1.WorkspaceCheckoutParams) { p.Format = guestv1.ObjectFormatSha256 },
			"format":       func(p *guestv1.WorkspaceCheckoutParams) { p.Format = "md5" },
			"id":           func(p *guestv1.WorkspaceCheckoutParams) { p.Id = "../x" },
			"one tunnel":   func(p *guestv1.WorkspaceCheckoutParams) { p.Tunnel.InputId = p.Tunnel.Id },
		} {
			params := good
			change(&params)

			err := machine.control.Call(t.Context(), "workspace.checkout", params, nil)
			if !errors.Is(err, guestconn.ErrNotSent) {
				t.Errorf("%s: %v", name, err)
			}
		}

		err := machine.control.Call(t.Context(), "workspace.checkout", struct{}{}, nil)
		if !errors.Is(err, guestconn.ErrNotSent) || machine.reason() != nil {
			t.Error("other params", err)
		}
	})
}

// answerCase is one answer of a guest to a checkout.
type answerCase struct {
	answer string
	want   func(error) bool
	ends   bool // the session
}

func TestCheckoutAnswers(t *testing.T) {
	t.Parallel()

	const answered = `{"jsonrpc":"2.0","id":"ID",`

	ended := func(err error) bool { return errors.Is(err, guestconn.ErrSessionEnded) }

	for name, test := range map[string]answerCase{
		"done": {
			answered + `"result":{"commit":"` + checkoutCommit + `"}}`,
			func(err error) bool { return err == nil }, false,
		},
		"failed": {
			answered + `"error":{"code":-32602,"message":"tail",` +
				`"data":{"reason":"bundle_too_short"}}}`,
			func(err error) bool {
				var failed *guestconn.GuestError

				return errors.As(err, &failed) && failed.Data.Reason == "bundle_too_short"
			}, false,
		},
		"short commit": {answered + `"result":{"commit":"0123"}}`, ended, true},
		"no commit":    {answered + `"result":{}}`, ended, true},
		"more": {
			answered + `"result":{"commit":"` + checkoutCommit + `","folder":"/"}}`, ended, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) { checkoutAnswered(t, test) })
		})
	}
}

func checkoutAnswered(t *testing.T, test answerCase) {
	t.Helper()

	machine := commanded(t)
	exec := machine.control.OpenExec("co")

	defer func() { _ = exec.Close() }()

	var result guestv1.WorkspaceCheckoutResult

	done := make(chan error, 1)

	go func() {
		done <- machine.control.Call(
			t.Context(), "workspace.checkout", checkoutParams(exec.Tunnel), &result,
		)
	}()

	machine.send(t, machine.receive(t), test.answer)

	err := <-done
	if !test.want(err) || (machine.reason() != nil) != test.ends {
		t.Errorf("%v, session %v", err, machine.reason())
	}

	if err != nil {
		return
	}

	// The guest has to open the streams once it has answered.
	_, lost := exec.ReadFrame()
	if result.Commit != checkoutCommit || !errors.Is(lost, guestconn.ErrNotOpened) {
		t.Error(result.Commit, lost)
	}
}

// A host that stops waiting for a checkout tells the guest to cancel it.
func TestCheckoutCancel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		ctx, cancel := context.WithCancel(t.Context())
		done := machine.call(ctx, "workspace.checkout",
			checkoutParams(guestv1.ExecTunnel{Id: "a", InputId: "b", Offset: nil}))
		callID := machine.receive(t)

		if !strings.HasPrefix(callID, "c_") {
			t.Fatal(callID)
		}

		cancel()
		machine.canceled(t, callID)

		err := <-done
		if !errors.Is(err, context.Canceled) || machine.reason() != nil {
			t.Error(err)
		}
	})
}
