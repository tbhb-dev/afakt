// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const startCommit = "0123456789012345678901234567890123456789"

// sends is a guest whose patch from startCommit is these parts, and then fails with err.
func sends(err error, parts ...string) func(context.Context, string, io.Writer) error {
	return func(_ context.Context, from string, out io.Writer) error {
		for _, part := range parts {
			_, failed := io.WriteString(out, part)
			if failed != nil || from != startCommit {
				return errFull
			}
		}

		return err
	}
}

// started returns the records of an instance that started from a commit.
func started(t *testing.T) *recorder {
	t.Helper()

	rec := recorderOf(managedFolder(t, managedProvider(t), profileOwner))
	watched(rec).Hydrated(startCommit)

	return rec
}

// wantPatch checks the record of the patch, and that the folder has the file of
// a whole patch and no other one of a patch.
func wantPatch(t *testing.T, rec *recorder, failure, patch string) {
	t.Helper()

	want := patchResult{
		ManagedInstance: rec.boot.ManagedInstance, Size: nil, Digest: "", Failure: failure,
	}
	files := []string{filepath.Join(rec.dir, patchRecord)}

	if failure == "" {
		sum := sha256.Sum256([]byte(patch))
		want.Size, want.Digest = new(int64(len(patch))), "sha256:"+hex.EncodeToString(sum[:])
		files = append([]string{filepath.Join(rec.dir, patchFile)}, files...)
	}

	var got patchResult

	_, err := readRecord(rec.dir, patchRecord, &got)
	data, _ := os.ReadFile(filepath.Clean(filepath.Join(rec.dir, patchFile)))
	there, _ := filepath.Glob(filepath.Join(rec.dir, patchFile+"*"))

	if err != nil || !reflect.DeepEqual(got, want) || string(data) != patch ||
		!slices.Equal(there, files) {
		t.Errorf("the record %+v, %v, %d bytes, %v", got, err, len(data), there)
	}
}

// Safety: at the end of an instance that started from a commit, a whole patch
// within the limits is in its folder, or no part of one, and the record says
// which. The guest makes it before its shutdown. The main process's end, a stop
// and the deadline all reach supervise as the stop here.
func TestPatchAtTheEnd(t *testing.T) {
	t.Parallel()

	const diff = "diff --git a/a b/a\n"

	missing, most := workloads.PatchMissingReason, strings.Repeat("p", workloads.MaxPatch)
	hangs := func(ctx context.Context, _ string, _ io.Writer) error {
		<-ctx.Done()

		return nil
	}

	for name, end := range map[string]struct {
		guest          func(context.Context, string, io.Writer) error
		failure, patch string
	}{
		"a change":           {sends(nil, diff), "", diff},
		"no change":          {sends(nil), "", ""},
		"the largest patch":  {sends(nil, most), "", most},
		"too large":          {sends(nil, most, "p"), workloads.PatchTooLargeReason, ""},
		"a broken transfer":  {sends(io.ErrUnexpectedEOF, diff), missing, ""},
		"a guest that hangs": {hangs, missing, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var ran []string

				stopping, rec := newHalt(), started(t)
				guest := guestThat(func(context.Context) error {
					ran = append(ran, "save")

					return nil
				})
				guest.patch = func(ctx context.Context, from string, out io.Writer) error {
					ran = append(ran, "patch")

					return end.guest(ctx, from, out)
				}
				stopping.records = rec
				stopping.stop()

				err := supervise(newEndingVM(), guest, stopping, io.Discard)
				if err != nil || !slices.Equal(ran, []string{"patch", "save"}) {
					t.Errorf("ran %v, %v", ran, err)
				}

				wantPatch(t, rec, end.failure, end.patch)
			})
		})
	}
}

// Safety: a guest that can't be asked anymore leaves no file, and the record
// says PatchMissing: after a kill, after a stop that's over, and after a boot
// that failed once the workspace had its files.
func TestPatchWithoutAGuest(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*recorder, *halt){
		"a kill": func(rec *recorder, stopping *halt) {
			stopping.force()
			rec.takePatch(stopping, guestThat(saves), io.Discard)
		},
		"a stop that's over": func(rec *recorder, stopping *halt) {
			stopping.lapse()
			rec.takePatch(stopping, guestThat(saves), io.Discard)
		},
		"a boot that failed": func(rec *recorder, _ *halt) {
			_ = recordMain(rec, func(mainExit, <-chan struct{}) error { return errGone })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rec := started(t)
			end(rec, newHalt())
			wantPatch(t, rec, workloads.PatchMissingReason, "")
		})
	}
}

// An instance without a start commit gets neither file.
func TestNoPatchWithoutACommit(t *testing.T) {
	t.Parallel()

	rec := recorderOf(managedFolder(t, managedProvider(t), profileOwner))
	rec.takePatch(newHalt(), guestThat(saves), io.Discard)

	there, err := filepath.Glob(filepath.Join(rec.dir, patchFile+"*"))
	if err != nil || len(there) != 0 {
		t.Errorf("the folder has %v, %v", there, err)
	}
}

// Liveness: a stop leaves the patch its grace period and a part of the time that
// the worker waits after it.
func TestAStopBoundsThePatch(t *testing.T) {
	t.Parallel()

	rec := started(t)
	rec.worker, rec.run = "its-worker", 1

	synctest.Test(t, func(t *testing.T) {
		var attached attachment

		stopping := newHalt()
		host, client := net.Pipe()

		go func() {
			_, _ = io.WriteString(client, `{"worker":"its-worker","run":1,"grace":10}`)
			_, _ = io.Copy(io.Discard, client)
		}()

		began := time.Now()
		takeGraceful(host, attached, rec, stopping)
		<-stopping.lapsed

		if took := time.Since(began); took != 10*time.Second+stopSlack-patchReserve {
			t.Errorf("the patch had %v", took)
		}

		_ = client.Close()
	})
}
