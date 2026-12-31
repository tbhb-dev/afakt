// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
)

func mustCreate(t *testing.T, image imagedisk.Image, streams workloads.Streams) []byte {
	t.Helper()

	var spec workloads.WorkloadSpec

	spec.Command, spec.Streams = []string{"sh"}, streams

	params, err := containerCreateParams(image, spec)
	if err == nil {
		err = imagedisk.CheckCreate(params)
	}

	if err != nil {
		t.Fatalf("streams %+v: %v", streams, err)
	}

	data, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestContainerRequest(t *testing.T) {
	t.Parallel()

	var image imagedisk.Image

	image.Digest = "sha256:" + strings.Repeat("a", 64)
	image.WorkingDir, image.Env = "/src", []string{"A=1"}

	wantPlain, err := json.Marshal(image.Container([]string{"sh"}))
	if err != nil {
		t.Fatal(err)
	}

	ttyStream := workloads.Streams{Input: true, Terminal: "xterm-256color"}

	for name, test := range map[string]struct {
		streams workloads.Streams
		want    string
		absent  string
	}{
		"plain": {workloads.Streams{Input: false, Terminal: ""}, string(wantPlain), ""},
		"input": {workloads.Streams{Input: true, Terminal: ""}, `"stdin":true`, `"env"`},
		"tty":   {ttyStream, `"env":["TERM=xterm-256color"]`, ""},
	} {
		got := string(mustCreate(t, image, test.streams))
		if !strings.Contains(got, test.want) ||
			(test.absent != "" && strings.Contains(got, test.absent)) {
			t.Fatalf("%s: %s", name, got)
		}
	}

	var spec workloads.WorkloadSpec

	spec.Command = []string{"sh"}
	spec.Streams = workloads.Streams{Input: false, Terminal: "xterm-256color"}

	_, err = containerCreateParams(image, spec)
	if !errors.Is(err, errTtyNeedsStdin) {
		t.Fatalf("tty without stdin: %v", err)
	}

	spec.Streams = workloads.Streams{Input: true, Terminal: "xterm\x00"}
	withNul, err := containerCreateParams(image, spec)

	if err != nil || imagedisk.CheckCreate(withNul) == nil {
		t.Fatalf("NUL TERM accepted: %v", err)
	}
}

// The main process is the image's entry point and then the person's words. Without
// words, the container is held open. The user is 1000, whichever form of root the
// image names.
func TestContainerArguments(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		words := rapid.SliceOfN(rapid.SampledFrom([]string{"a", "-b", "", "c d"}), 0, 3)

		var (
			image imagedisk.Image
			spec  workloads.WorkloadSpec
		)

		image.Digest = "sha256:" + strings.Repeat("a", 64)
		image.Entrypoint, image.Cmd = words.Draw(run, "entrypoint"), words.Draw(run, "cmd")
		image.User = rapid.SampledFrom([]string{
			"", "1000", runUser, "root", "0", "root:root", "0:0",
		}).Draw(run, "user")
		spec.Command = words.Draw(run, "words")

		params, err := containerCreateParams(image, spec)

		err = errors.Join(err, checkImageConfig(image))
		if err != nil {
			run.Fatal(err)
		}

		if params.User != runUser || params.Hold != (len(spec.Command) == 0) {
			run.Fatalf("user %q, hold %t", params.User, params.Hold)
		}

		if params.Hold && params.Args != nil {
			run.Fatalf("a held container starts %q", *params.Args)
		}

		want := append(append([]string{}, image.Entrypoint...), spec.Command...)
		if !params.Hold && (params.Args == nil || !slices.Equal(*params.Args, want)) {
			run.Fatalf("args %v, want %q", params.Args, want)
		}
	})
}
