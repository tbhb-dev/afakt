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

	guest "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// patching is a guest whose patch is these bytes, and then fails with failed.
type patching struct {
	fakeGuest

	patch  string
	failed error
}

func (g patching) Diff(
	_ context.Context, _ string, out io.Writer,
) (workloads.GuestDiff, error) {
	var left workloads.GuestDiff

	_, err := io.WriteString(out, g.patch)

	return left, errors.Join(err, g.failed)
}

// patchOf has the proxy ask this guest for its patch.
func patchOf(t *testing.T, operations guest.Operations) ([]byte, error) {
	t.Helper()

	handler, err := guest.New(guest.Deps{Guest: operations})
	if err != nil || handler == nil {
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	routes := http.NewServeMux()
	handler.RegisterHTTP(routes)

	around := newSigning(t)
	around.guest(routes)

	session, err := around.signIn(t.Context())
	if err != nil || session == nil {
		t.Fatal(err)

		return nil, err
	}

	t.Cleanup(func() { _ = session.Close() })

	asked := newContainers()
	asked.guest = session
	close(asked.ready)

	return asked.Patch(t.Context(), strings.Repeat("a", 40))
}

// Safety: the proxy gives a patch only if it's whole and within the limit, and gives a patch over the limit a reason
// of its own.
func TestPatchOfTheGuest(t *testing.T) {
	t.Parallel()

	const small = "the patch"

	for name, row := range map[string]struct {
		sent, got    string
		failed       error
		whole, large bool
	}{
		"a patch":   {sent: small, got: small, failed: nil, whole: true, large: false},
		"too large": {sent: strings.Repeat("p", workloads.MaxPatch+1), got: "", failed: nil, whole: false, large: true},
		"a failure": {sent: small, got: "", failed: errNoSite, whole: false, large: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			patch, err := patchOf(t, patching{
				Operations: nil, orders: nil, queries: nil, answers: nil,
				patch: row.sent, failed: row.failed,
			})

			refused, found := errors.AsType[*workloads.GuestError](err)
			large := found && refused.Reason == workloads.PatchTooLargeReason

			if string(patch) != row.got || (err == nil) != row.whole || large != row.large {
				t.Errorf("got %d bytes and %v", len(patch), err)
			}
		})
	}
}

// Safety: without a guest, there's no patch.
func TestPatchWithoutAGuest(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	patch, err := newContainers().Patch(ctx, strings.Repeat("a", 40))
	if err == nil || patch != nil {
		t.Errorf("got %d bytes and %v", len(patch), err)
	}
}
