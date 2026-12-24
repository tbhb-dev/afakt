// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	containerd = "github.com/containerd/containerd/v2"
	// The guest stays on the 2.3 line, which has long-term support, and has at
	// least this patch of it.
	releaseLine, oldestPatch = "v2.3.", 9
)

// only returns the one version that pattern finds in the file that env names.
func only(t *testing.T, env, pattern string) string {
	t.Helper()

	data, err := os.ReadFile(os.Getenv(env)) //nolint:gosec // The build names the file.
	if err != nil {
		t.Fatal(err)
	}

	found := regexp.MustCompile(pattern).FindAllSubmatch(data, -1)
	if len(found) != 1 {
		t.Fatalf("%s names %s %d times, want once", os.Getenv(env), containerd, len(found))
	}

	return string(found[0][1])
}

// advisories asks OSV for the open advisories of one release of containerd.
func advisories(ctx context.Context, t *testing.T, version string) []string {
	t.Helper()

	query := map[string]any{
		"package": map[string]string{"ecosystem": "Go", "name": containerd},
		"version": strings.TrimPrefix(version, "v"),
	}

	body, err := json.Marshal(query)
	if err != nil {
		t.Fatal(err)
	}

	const address = "https://api.osv.dev/v1/query"

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)

		return nil
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("OSV answered %s", response.Status)
	}

	var answer struct {
		Vulns []struct {
			ID        string `json:"id"`
			Withdrawn string `json:"withdrawn"`
		} `json:"vulns"`
		Next string `json:"next_page_token"` //nolint:tagliatelle // OSV's name.
	}

	err = json.UnmarshalRead(response.Body, &answer)
	if err != nil {
		t.Fatal(err)
	}

	if answer.Next != "" {
		t.Fatal("OSV has more advisories than it sent")
	}

	var open []string

	for _, found := range answer.Vulns {
		if found.Withdrawn == "" {
			open = append(open, found.ID)
		}
	}

	return open
}

// TestContainerdAdvisories fails when the guest's containerd has a known
// vulnerability. Its answer changes without a change here, so it runs by hand.
func TestContainerdAdvisories(t *testing.T) {
	t.Parallel()

	name := regexp.QuoteMeta(containerd)
	version := only(t, "AFAKT_GO_MOD", `(?m)^(?:require)?\s*`+name+` (v\S+)$`)

	if vendored := only(t, "AFAKT_VENDORED", `(?m)^# `+name+` (v\S+)$`); vendored != version {
		t.Fatalf("go.mod requires %s, and vendor/modules.txt has %s", version, vendored)
	}

	var patch int

	_, err := fmt.Sscanf(version, releaseLine+"%d", &patch)
	if err != nil || version != fmt.Sprint(releaseLine, patch) || patch < oldestPatch {
		t.Fatalf("go.mod requires %s, want %s%d or later", version, releaseLine, oldestPatch)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	// OSV has no findings for a name that it doesn't know either.
	if len(advisories(ctx, t, "v2.1.5")) == 0 {
		t.Fatal("OSV doesn't know the advisories of containerd v2.1.5")
	}

	if open := advisories(ctx, t, version); len(open) > 0 {
		t.Fatalf("containerd %s has open advisories: %s", version, strings.Join(open, ", "))
	}

	today := time.Now().UTC().Format(time.DateOnly)
	t.Logf("containerd %s has no open advisory on %s", version, today)
}
