// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// withInput runs with source as standard input, and returns the reference that the
// workload was created with, the exit status and what went to standard error.
func withInput(
	ctx context.Context, fake *fakeServer, source io.Reader,
) (*workloads.WorkloadContentRef, int, string) {
	var stdout, stderr, errs strings.Builder

	var created *workloads.WorkloadContentRef

	request := baseRequest(fake, &stdout, &stderr, &errs)
	request.Input = source
	create := request.Ops.Create
	request.Ops.Create = func(
		ctx context.Context, server run.Server, spec run.Spec,
	) (*workloads.Workload, error) {
		created = spec.StdinContent

		return create(ctx, server, spec)
	}

	err := run.Run(ctx, fake, request)
	code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

	return created, code, errs.String()
}

func TestRunStoresAllOfStandardInputBeforeItCreates(t *testing.T) {
	t.Parallel()

	for input, digest := range map[string]string{
		"":    "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"abc": "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	} {
		fake := newFakeServer()
		ref, code, errs := withInput(
			t.Context(),
			fake,
			iotest.OneByteReader(strings.NewReader(input)),
		)

		if code != 0 || fake.input != input || fake.inputDigest != digest ||
			ref == nil || ref.Digest != digest || ref.Size != len(input) {
			t.Errorf("%q: code %d, stored %q as %s, ref %+v, %s",
				input, code, fake.input, fake.inputDigest, ref, errs)
		}
	}
}

// Safety: a workload is never created with a part of the input.
func TestRunCreatesNothingWithoutTheWholeInput(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		input io.Reader
		setup func(*fakeServer)
		want  string
	}{
		"broken": {
			iotest.TimeoutReader(strings.NewReader("a prompt")), func(*fakeServer) {},
			"read standard input",
		},
		"too large": {
			strings.NewReader(strings.Repeat("a", 8<<20+1)), func(*fakeServer) {},
			"content-too-large",
		},
		"refused": {
			strings.NewReader("a"), func(f *fakeServer) { f.inputErr = errNoWorker },
			"no-worker-fits",
		},
		"empty answer": {
			strings.NewReader("a"), func(f *fakeServer) { f.inputEmpty = true },
			"server-answer",
		},
	} {
		created := false
		fake := newFakeServer()
		fake.onCreate = func() { created = true }
		test.setup(fake)

		_, code, errs := withInput(t.Context(), fake, test.input)

		if code != 125 || created || !strings.Contains(errs, test.want) {
			t.Errorf("%s: code %d, created %t, %q", name, code, created, errs)
		}
	}
}

func TestRunGivesUpAnInputThatNeverEnds(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	source, out := io.Pipe()

	defer func() { _ = out.Close() }()

	cancel()

	fake := newFakeServer()
	fake.onCreate = func() { t.Error("created a workload") }

	_, code, errs := withInput(ctx, fake, source)
	if code == 0 || fake.input != "" {
		t.Errorf("code %d, stored %q, %q", code, fake.input, errs)
	}
}

func TestRunSaysWhyAWorkerRefused(t *testing.T) {
	t.Parallel()

	var stdout, stderr, errs strings.Builder

	message := "the image's USER is \"redis\""
	ended := endedInstance(workloads.WorkloadInstanceStatusPhaseFailed, -1, "ImageInvalid")
	ended.Refusal = &workloads.WorkloadInstanceRefusal{
		WorkerName: "one", Reason: "ImageInvalid", Message: &message, Count: 0,
	}

	fake := newFakeServer()
	fake.instances = []*workloads.WorkloadInstance{ended}

	err := run.Run(t.Context(), fake, baseRequest(fake, &stdout, &stderr, &errs))
	code := cli.Exit(err, &errs, cli.OutputMode{Format: "", Agent: false})

	if code != 125 || !strings.Contains(errs.String(), "USER is \\\"redis") {
		t.Errorf("code %d, %q", code, errs.String())
	}
}
