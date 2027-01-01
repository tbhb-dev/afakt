// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"context"
	"errors"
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

		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"bytes":9,"sha256":"`+strings.Repeat("0", 64)+
			`","nested_repositories":[],"ignored_new_files":0}`)
	})
}

// patchAsk is what a guest answers to the call for the patch, and what the
// supervisor gets of it.
type patchAsk struct {
	//exhaustruct:optional
	sent string
	//exhaustruct:optional
	failed error
	//exhaustruct:optional
	tamper func(http.Handler) http.Handler
	//exhaustruct:optional
	got string
	//exhaustruct:optional
	large bool // The error is [workloads.ErrPatchTooLarge].
	//exhaustruct:optional
	whole bool
}

// Safety: through the real proxy, the supervisor gets a patch from the start
// commit only if it's whole, within the limit, and of the size and digest that
// the guest names. Liveness: the guest then still takes the shutdown.
func TestPatchFromTheGuest(t *testing.T) {
	t.Parallel()

	const small = "the patch"

	most := strings.Repeat("p", workloads.MaxPatch)

	for name, ask := range map[string]patchAsk{
		"a patch":                   {sent: small, got: small, whole: true},
		"no change":                 {whole: true},
		"the largest patch":         {sent: most, got: most, whole: true},
		"too large":                 {sent: most + "p", large: true},
		"a guest's failure":         {failed: errFixtureSite},
		"a status of another patch": {sent: small, tamper: lies},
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
	from := make(chan string, 1)
	fixture.tamper = ask.tamper
	fixture.guest.workspace = workloads.WorkspaceStatus{Commit: commit, Branch: ""}
	fixture.guest.diff = func(asked string, out io.Writer) error {
		from <- asked

		_, err := io.WriteString(out, ask.sent)

		return errors.Join(err, ask.failed)
	}

	instance := fixture.instance(ctx, http.StatusOK)
	instance.Receipt.Workspace = &workloads.JobWorkspace{Git: &workloads.JobGit{
		Repository: "https://example.test/patched.git", Ref: "", Branch: "", CreateBranch: false,
	}}
	started := ""
	instance.Hydrated = func(named string) { started = named }

	booted, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || booted == nil || started != commit {
		t.Fatalf("started from %q, %v", started, err)

		return
	}

	t.Cleanup(booted.Close)

	var patch bytes.Buffer

	taker, ok := booted.(*session)
	if !ok {
		t.Fatalf("the session is a %T", booted)

		return
	}

	err = taker.Patch(ctx, started, &patch)
	ask.check(t, patch.String(), err)

	if asked := receive(ctx, t, from); asked == nil || *asked != commit {
		t.Errorf("the guest was asked for a patch from %v", asked)
	}

	err = booted.Save(context.WithoutCancel(ctx))
	if err != nil {
		t.Errorf("after the patch, the guest didn't shut down: %v", err)
	}
}

func (ask patchAsk) check(t *testing.T, patch string, err error) {
	t.Helper()

	if (err == nil) != ask.whole || errors.Is(err, workloads.ErrPatchTooLarge) != ask.large ||
		patch != ask.got {
		t.Errorf("got %d bytes and %v", len(patch), err)
	}
}
