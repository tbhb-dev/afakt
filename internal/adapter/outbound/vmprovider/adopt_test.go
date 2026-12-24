// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private launch record.

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/control"
)

func TestControlKeyAdoption(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var plan boot

	plan.Key = make([]byte, control.KeySize)

	_, err := rand.Read(plan.Key)
	if err != nil {
		t.Fatal(err)
	}

	err = writeBoot(dir, plan)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(dir, "spec"))
	if err != nil || info == nil {
		t.Errorf("boot record: %v", err)

		return
	}

	if info.Mode().Perm() != privateFile {
		t.Fatal("boot record is not private")
	}

	var handle guest

	request := plan
	request.Key = nil

	err = handle.adoptKey(dir, request)
	if err != nil || !bytes.Equal(handle.key, plan.Key) {
		t.Fatal("control key was not recovered", err)
	}

	request.Spec.ImageRef = "different"
	if !errors.Is(handle.adoptKey(dir, request), os.ErrExist) {
		t.Fatal("adopted a different boot record")
	}
}
