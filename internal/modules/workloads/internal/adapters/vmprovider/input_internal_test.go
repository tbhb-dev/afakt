// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Safety: the supervisor gets the whole input that the receipt names, or no
// input at all, so that no process gets a part of it.
func TestRecorderInput(t *testing.T) {
	t.Parallel()

	ref := func(text string) *workloads.ContentRef {
		return &workloads.ContentRef{
			ID: "content", Size: int64(len(text)), Digest: domain.Digest([]byte(text)),
		}
	}

	dir := t.TempDir()
	write(t, dir, inputFile, "a prompt")

	boot := new(recorder)
	boot.dir = dir

	data, err := boot.input(ref("a prompt"))
	if err != nil || string(data) != "a prompt" {
		t.Errorf("the whole input: %q, %v", data, err)
	}

	data, err = boot.input(nil)
	if err != nil || data != nil {
		t.Errorf("an instance without an input: %q, %v", data, err)
	}

	missing := new(recorder)
	missing.dir = t.TempDir()

	for name, test := range map[string]struct {
		boot *recorder
		want *workloads.ContentRef
	}{
		"longer in the receipt": {boot, ref("a prompt, and more")},
		"other bytes":           {boot, ref("a_prompt")},
		"no file":               {missing, ref("")},
	} {
		data, err := test.boot.input(test.want)
		if !errors.Is(err, errInput) || data != nil {
			t.Errorf("%s: %q, %v", name, data, err)
		}
	}
}

// A receipt's input lasts with the claim, and a repeated answer can't change it.
func TestSameContent(t *testing.T) {
	t.Parallel()

	one := &workloads.ContentRef{ID: "one", Size: 1, Digest: "a"}
	two := &workloads.ContentRef{ID: "two", Size: 1, Digest: "a"}

	for _, test := range []struct {
		a, b *workloads.ContentRef
		want bool
	}{
		{nil, nil, true},
		{one, one, true},
		{one, two, false},
		{one, nil, false},
		{nil, one, false},
		{new(workloads.ContentRef), nil, false},
	} {
		if got := sameContent(test.a, test.b); got != test.want {
			t.Errorf("%+v and %+v: got %t", test.a, test.b, got)
		}
	}
}

// A refused USER says why in words that the person who started the workload gets.
func TestRefusedUserSaysWhy(t *testing.T) {
	t.Parallel()

	var image imagedisk.Image

	image.User = "101"

	refused, ok := errors.AsType[*workloads.ImageError](checkImageConfig(image))
	if !ok || !errors.Is(refused, workloads.ErrUnsupported) ||
		!strings.Contains(refused.Reason, "USER is 101") {
		t.Errorf("got %+v", refused)
	}
}
