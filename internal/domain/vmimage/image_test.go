// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/vmimage"
)

func TestCatalog(t *testing.T) {
	t.Parallel()

	var old, recent vmimage.Image

	old.Digest, recent.Digest = "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	recent.Added = time.Unix(1, 0)
	images := []vmimage.Image{old, recent}

	got := vmimage.Catalog(images, []string{old.Digest, old.Digest})
	if len(got) != 2 || got[0].Digest != recent.Digest || got[1].ShortDigest != strings.Repeat("a", 12) ||
		got[0].Workloads == nil || *got[0].Workloads != 0 ||
		got[1].Workloads == nil || *got[1].Workloads != 2 {
		t.Fatalf("%+v", got)
	}

	// One workload with an unknown image could use any of them.
	for _, image := range vmimage.Catalog(images, []string{old.Digest, ""}) {
		data, err := json.Marshal(image)
		if err != nil || !strings.Contains(string(data), `"workloads":null`) {
			t.Fatalf("%s: %v", data, err)
		}
	}
}
