// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// lies has the guest name another size and digest for its patch than those of
// what it sent.
func lies(guest http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasPrefix(request.URL.Path, "/v1/transfers/") {
			guest.ServeHTTP(writer, request)

			return
		}

		_, _ = io.WriteString(writer, `{"bytes":9,"sha256":"`+strings.Repeat("0", 64)+
			`","nested_repositories":[],"ignored_new_files":0}`)
	})
}

// patchAsk is what a guest sends for a patch, and what the supervisor gets of it.
type patchAsk struct {
	sent, got, outcome string
	tamper             func(http.Handler) http.Handler
}

// Safety: through the real proxy, the supervisor gets a patch from the commit
// only if it's whole, within the limit, and of the size and digest that the
// guest names. Liveness: the guest then still takes the shutdown.
func TestPatchFromTheGuest(t *testing.T) {
	t.Parallel()

	const small = "the patch"

	large := strings.Repeat("p", workloads.MaxPatch+1)

	for name, ask := range map[string]patchAsk{
		"a patch":          {small, small, "<nil>", nil},
		"too large":        {large, "", workloads.ErrPatchTooLarge.Error(), nil},
		"a lying transfer": {small, "", "relay_failed", lies},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ask.run(t)
		})
	}
}

func (ask patchAsk) run(t *testing.T) {
	t.Helper()

	ctx, fixture := newWorld(t, realProxy)
	commit := strings.Repeat("a", 40)
	fixture.tamper = ask.tamper
	fixture.guest.diff = func(from string, out io.Writer) error {
		if from != commit {
			return errFixtureSite
		}

		_, err := io.WriteString(out, ask.sent)

		return errors.Join(err)
	}

	supervised, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))

	booted, ok := supervised.(*session)
	if err != nil || !ok {
		t.Fatal(err)

		return
	}

	t.Cleanup(booted.Close)

	var patch bytes.Buffer

	err = booted.Patch(ctx, commit, &patch)
	if !strings.Contains(fmt.Sprint(err), ask.outcome) || patch.String() != ask.got {
		t.Errorf("got %d bytes and %v", patch.Len(), err)
	}

	err = booted.Save(ctx)
	if err != nil {
		t.Errorf("after the patch, the guest didn't shut down: %v", err)
	}
}
