// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// patching is a guest whose patch is sent, and then fails with failed.
type patching struct {
	fakeGuest

	sent   string
	failed error
}

func (g patching) Diff(
	_ context.Context, _ string, out io.Writer,
) (workloads.GuestDiff, error) {
	var left workloads.GuestDiff

	_, err := io.WriteString(out, g.sent)

	return left, errors.Join(err, g.failed)
}

// patchOf asks the proxy for the patch of a guest that has signed in.
func (g patching) patchOf(t *testing.T) ([]byte, error) {
	t.Helper()

	boot := newSigning(t)

	handler, err := guest.New(guest.Deps{Guest: g})
	if err != nil || handler == nil {
		t.Fatal(err)

		return nil, err
	}

	routes := http.NewServeMux()
	handler.RegisterHTTP(routes)

	far := boot.connect()

	go func() { _ = handler.Serve(t.Context(), far, boot.peer, routes) }()

	session, err := boot.signIn(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	orders := newContainers()
	orders.guest = session
	close(orders.ready)

	return orders.Patch(t.Context(), strings.Repeat("a", 40))
}

// Safety: the proxy gives the guest's patch only if it's whole and within the
// limit, and a refusal says if it was too large.
func TestPatch(t *testing.T) {
	t.Parallel()

	fake := fakeGuest{Operations: nil, orders: nil}

	large := strings.Repeat("p", workloads.MaxPatch+1)

	for name, test := range map[string]struct {
		guest       patching
		got, reason string
	}{
		"whole":     {patching{fake, "the patch", nil}, "the patch", ""},
		"too large": {patching{fake, large, nil}, "", workloads.PatchTooLargeReason},
		"a failure": {patching{fake, "", errNoSite}, "", "internal"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := test.guest.patchOf(t)
			reason := ""

			refusal, refused := errors.AsType[*workloads.GuestError](err)
			if refused {
				reason = refusal.Reason
			}

			if string(got) != test.got || reason != test.reason || (err == nil) != (test.reason == "") {
				t.Errorf("got %d bytes and %v", len(got), err)
			}
		})
	}
}
