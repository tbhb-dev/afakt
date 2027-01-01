// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	patchOwner = `{"instance":"workload_instance_01kc000000e008000000000001","reservation":2,"attempt":1`
	patchText  = "diff"
	noFile     = "no file"
	asFolder   = "a folder"
)

// patchCase is what a supervisor has left, and what the worker makes of it.
type patchCase struct {
	record, file string
	want         workloads.KeptPatch
}

func patchRecordOf(data string) string {
	return patchOwner + `,"size":` + strconv.Itoa(len(data)) +
		`,"digest":"` + domain.Digest([]byte(data)) + `"}`
}

func wholePatch(data string) workloads.KeptPatch {
	return workloads.KeptPatch{Data: []byte(data), Digest: domain.Digest([]byte(data))}
}

func patchCases() map[string]patchCase {
	record := patchRecordOf(patchText)
	missing := workloads.KeptPatch{Failure: workloads.PatchMissing}
	tooLarge := workloads.KeptPatch{Failure: workloads.PatchTooLarge}
	large := strings.Repeat("x", workloads.MaxPatchSize+1)

	return map[string]patchCase{
		"whole":          {record, patchText, wholePatch(patchText)},
		"empty":          {patchRecordOf(""), "", wholePatch("")},
		"no record":      {"", patchText, workloads.KeptPatch{}},
		"too large":      {patchOwner + `,"failure":"PatchTooLarge"}`, noFile, tooLarge},
		"failed":         {patchOwner + `,"failure":"PatchMissing"}`, patchText, missing},
		"other bytes":    {record, "dirt", missing},
		"other size":     {record, "diff and more", missing},
		"over the limit": {patchRecordOf(large), large, missing},
		"no file":        {record, noFile, missing},
		"a folder":       {record, asFolder, missing},
		"damaged record": {"{", patchText, missing},
		"other instance": {strings.Replace(record, `n":2`, `n":3`, 1), patchText, missing},
	}
}

func TestPatch(t *testing.T) {
	t.Parallel()

	for name, test := range patchCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider := managedProvider(t)
			dir := managedFolder(t, provider, "patched")

			if test.record != "" {
				write(t, dir, patchRecord, test.record)
			}

			switch test.file {
			case noFile:
			case asFolder:
				err := os.Mkdir(filepath.Join(dir, patchFile), privateDir)
				if err != nil {
					t.Fatal(err)
				}
			default:
				write(t, dir, patchFile, test.file)
			}

			var instance workloads.Folder

			instance.Dir, instance.InstanceID, instance.Reservation = dir, anInstance().Instance, 2

			got, err := provider.Patch(instance)
			if err != nil || !reflect.DeepEqual(got, test.want) {
				t.Errorf("patch = %d bytes %q %q, %v", len(got.Data), got.Digest, got.Failure, err)
			}
		})
	}
}

// The send reads what the recorder has written: a whole patch with its size and
// digest, and of one over the limit only why there's none.
func TestPatchFromTheRecorderToTheSend(t *testing.T) {
	t.Parallel()

	tooLarge := workloads.KeptPatch{Failure: workloads.PatchTooLarge}

	for name, test := range map[string]struct {
		parts []string
		want  workloads.KeptPatch
	}{
		"whole":             {[]string{patchText}, wholePatch(patchText)},
		"one byte too many": {[]string{strings.Repeat("p", workloads.MaxPatch), "p"}, tooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider := managedProvider(t)
			rec := recorderOf(managedFolder(t, provider, profileOwner))
			watched(rec).Hydrated(startCommit)

			guest := newStubborn(0)
			guest.patch = sends(nil, test.parts...)
			rec.takePatch(newHalt(), guest, io.Discard)

			got, err := provider.Patch(onlyInstance(t, provider))
			if err != nil || !reflect.DeepEqual(got, test.want) {
				t.Errorf("patch = %d bytes %q %q, %v", len(got.Data), got.Digest, got.Failure, err)
			}
		})
	}
}
