// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	"go.tbhb.dev/afakt/internal/driver/folders"
)

// newHost returns a host with folders of its own, and the folder of the workload with
// this ID. The folder of a test is too long for a socket's address under Bazel.
func newHost(t *testing.T, workloadID string) (local.Host, string) {
	t.Helper()

	err := local.Unavailable()
	if err != nil {
		t.Skip(err)
	}

	state, err := os.MkdirTemp("/tmp", "held") //nolint:usetesting // See above.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(state) })

	var (
		paths    folders.Folders
		provider vmprovider.Provider
	)

	paths.State, provider.State = state, state
	find := func(context.Context) (folders.Folders, error) { return paths, nil }

	return local.Host{Folders: find}, provider.Folder(workloadID)
}

// A command for a workload that isn't there names it, and leaves nothing behind.
func TestUnknownWorkload(t *testing.T) {
	t.Parallel()

	here, dir := newHost(t, "missing")

	_, viewed := here.View(t.Context(), "missing")
	_, entered := here.Enter(t.Context(), "missing", time.Minute)
	deleted := here.Delete(t.Context(), "missing")

	for call, err := range map[string]error{"view": viewed, "enter": entered, "delete": deleted} {
		if !errors.Is(err, os.ErrNotExist) ||
			!strings.Contains(fmt.Sprint(err), `no such local workload "missing"`) {
			t.Errorf("%s: %v", call, err)
		}
	}

	found, listed := here.List(t.Context())
	waited := here.Wait(t.Context(), t.Logf, "missing")
	_, made := os.Stat(dir)

	if len(found) != 0 || errors.Join(listed, waited) != nil || !errors.Is(made, os.ErrNotExist) {
		t.Errorf("found %v, %v, %v, %v", found, listed, waited, made)
	}
}

// If the folders can't be found, each call says why and looks nowhere else.
func TestMissingFolders(t *testing.T) {
	t.Parallel()

	here, _ := newHost(t, "missing")
	here.Folders = func(context.Context) (folders.Folders, error) {
		var none folders.Folders

		return none, os.ErrInvalid
	}

	guest, entered := here.Enter(t.Context(), "missing", time.Minute)
	_, ended, exited := here.Exited(t.Context(), "missing")
	_, viewed := here.View(t.Context(), "missing")
	_, listed := here.List(t.Context())

	for call, err := range map[string]error{
		"enter": entered, "exited": exited, "view": viewed, "list": listed,
		"delete": here.Delete(t.Context(), "missing"),
		"wait":   here.Wait(t.Context(), t.Logf, "missing"),
	} {
		if !errors.Is(err, os.ErrInvalid) {
			t.Errorf("%s: %v", call, err)
		}
	}

	if guest != nil || ended {
		t.Errorf("got the guest %v, ended %t", guest, ended)
	}
}
