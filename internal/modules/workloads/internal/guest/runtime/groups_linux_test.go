// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"
)

// additionalGroups is containerd's own lookup of user's groups in the files of
// an image at root, for a container without a snapshot, as afakt's is.
func additionalGroups(root, user string) ([]uint32, error) {
	//nolint:exhaustruct_v5 // The lookup reads nothing else.
	spec := oci.Spec{
		Root:    &specs.Root{Path: root, Readonly: false},
		Process: &specs.Process{User: specs.User{UID: 1000, GID: 1000}},
	}

	var container containers.Container

	err := oci.WithAdditionalGIDs(user)(context.Background(), nil, &container, &spec)

	return spec.Process.User.AdditionalGids, err
}

func image(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()

	err := os.Mkdir(filepath.Join(root, "etc"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	for name, content := range files {
		err = os.WriteFile(filepath.Join(root, "etc", name), []byte(content), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func TestAdditionalGroups(t *testing.T) {
	t.Parallel()

	const accounts = "dev:x:1000:1000::/home/dev:/bin/sh\n"

	// Short lines, so that the limit is on the file and not on a line.
	line := "g:x:1:\n"
	tooBig := strings.Repeat(line, (10<<20)/len(line)+1)

	for _, test := range []struct {
		name, user string
		files      map[string]string
		groups     []uint32
		failure    string
	}{
		{
			name: "groups of a user", user: "1000", groups: []uint32{1000, 27, 100}, failure: "",
			files: map[string]string{
				"passwd": accounts, "group": "dev:x:1000:\nsudo:x:27:dev\nusers:x:100:other,dev\nno:x:5:other\n",
			},
		},
		// The main container asks for "1000:1000".
		{name: "no files", user: "1000:1000", files: nil, groups: []uint32{1000}, failure: ""},
		{name: "no passwd", user: "1000", files: nil, groups: []uint32{1000}, failure: ""},
		{
			name: "a group file over the limit", user: "1000:1000", groups: []uint32{1000},
			files: map[string]string{"group": tooBig}, failure: `"etc/group" exceeds 10485760 bytes`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			groups, err := additionalGroups(image(t, test.files), test.user)

			switch {
			case test.failure == "" && err != nil:
				t.Fatal(err)
			case test.failure != "" && (err == nil || !strings.Contains(err.Error(), test.failure)):
				t.Fatalf("error %v, want %s", err, test.failure)
			}

			if !slices.Equal(groups, test.groups) {
				t.Errorf("groups %v, want %v", groups, test.groups)
			}
		})
	}
}
