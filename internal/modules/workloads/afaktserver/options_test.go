// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/sdk/go/worker"
	workloadsapi "go.tbhb.dev/afakt/sdk/go/workloads"
)

// tags are the tags of registries in memory, and what was asked of them.
type tags struct {
	digests map[string]string
	err     error
	asked   []string
}

func (r *tags) Digest(_ context.Context, written string) (string, error) {
	r.asked = append(r.asked, written)

	return r.digests[written], r.err
}

func digestOf(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func jobRequest(key, written string) workloads.CreateWorkloadRequest {
	return workloads.CreateWorkloadRequest{
		ProjectID: "", Name: "", RequestKey: key, TTL: time.Hour,
		Spec: workloads.JobSpec{
			Type: "job", Resources: workloads.JobResources{VCPUs: 2, Memory: "8GiB"},
			Containers: []workloads.JobContainer{
				{Name: "main", Image: written, Command: []string{"true"}},
			},
			LLMProfile: "", Credentials: nil, AllowPrivate: nil,
		},
	}
}

// Safety: a tag is resolved once. A retry with the same key and spec gets the
// same workload after the tag moved, and the worker gets the first digest.
func TestTagIsResolvedOnce(t *testing.T) {
	t.Parallel()

	images := &tags{digests: map[string]string{"alpine:3.22": digestOf("1")}, err: nil, asked: nil}
	srv, module := startWith(t, images)

	first, err := module.CreateWorkload(t.Context(), jobRequest("key", "alpine:3.22"))
	check(t, err)

	images.digests["alpine:3.22"] = digestOf("2")

	again, err := module.CreateWorkload(t.Context(), jobRequest("key", "alpine:3.22"))
	check(t, err)

	if again.ID != first.ID || again.ImageDigest != digestOf("1") || len(images.asked) != 1 {
		t.Fatalf("a retry got %s at %s, asked %v", again.ID, again.ImageDigest, images.asked)
	}

	_, err = module.CreateWorkload(t.Context(), jobRequest("key", "alpine:3.21"))
	if !errors.Is(err, workloads.ErrWorkloadRequestConflict) {
		t.Errorf("another spec under the same key: %v", err)
	}

	view, err := srv.people.GetWorkloadWithResponse(t.Context(), first.ID)
	if err != nil {
		panic(err)
	}

	found := view.JSON200
	if *found.Spec.Containers[0].Image != "alpine:3.22" ||
		!slices.Equal(found.Status.Images, []workloadsapi.WorkloadImage{
			{Name: "main", Digest: digestOf("1")},
		}) {
		t.Errorf("view shows %+v, %+v", found.Spec, found.Status)
	}

	workload := &workloadsapi.Workload{Id: first.ID, FirstInstanceID: first.FirstInstanceID}
	claim := srv.offered(t, workload)

	needs, err := srv.worker.GetInstancePreparationWithResponse(
		t.Context(), first.FirstInstanceID,
		&worker.GetInstancePreparationParams{Id: workerID, Run: 1, Reservation: claim.Reservation},
	)
	if err != nil {
		panic(err)
	}

	if needs.JSON200.Image != "alpine:3.22" || needs.JSON200.ImageDigest != digestOf("1") {
		t.Errorf("the worker prepares %+v", needs.JSON200)
	}
}

// The default image is written into the spec, and its tag resolved.
func TestDefaultImage(t *testing.T) {
	t.Parallel()

	images := &tags{
		digests: map[string]string{workloads.DefaultImage: digestOf("3")}, err: nil, asked: nil,
	}
	srv, _ := startWith(t, images)

	given := spec()
	given.Containers[0].Image = nil

	created, err := srv.people.CreateWorkloadWithResponse(t.Context(), given)
	if err != nil {
		panic(err)
	}

	got := created.JSON201
	if *got.Spec.Containers[0].Image != workloads.DefaultImage ||
		got.Status.Images[0].Digest != digestOf("3") {
		t.Errorf("created %+v, %+v", got.Spec, got.Status)
	}
}

// Safety: a reference that can't be resolved is refused with a message that
// names it, and nothing is recorded.
func TestUnresolvedImageRecordsNothing(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		digest string
		err    error
		status string
		want   string
	}{
		"missing": {"", workloads.ErrImageNotFound, "ImageNotResolved", "doesn't have it"},
		"private": {"", workloads.ErrImageRefused, "ImageNotResolved", "without a sign-in"},
		"down": {
			"", errors.New("dial tcp: hunter2"), "ImageNotResolved", "can't be asked",
		},
		"no digest":  {"sha256:short", nil, "ImageNotResolved", "can't be asked"},
		"unreadable": {"", workloads.ErrImageReference, invalidRequest, "Docker reads"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			images := &tags{
				digests: map[string]string{"debian:nope": test.digest}, err: test.err, asked: nil,
			}
			srv, _ := startWith(t, images)

			given := spec()
			given.Containers[0].Image = new("debian:nope")

			_, err := srv.people.CreateWorkloadWithResponse(t.Context(), given)
			if code(err) != test.status || !strings.Contains(err.Error(), test.want) ||
				strings.Contains(err.Error(), "hunter2") ||
				test.status == "ImageNotResolved" && !strings.Contains(err.Error(), "debian:nope") {
				t.Errorf("refused with %v", err)
			}

			listed, err := srv.people.ListWorkloadsWithResponse(t.Context(), nil)
			if err != nil {
				panic(err)
			}

			if listed.JSON200.Total != 0 {
				t.Errorf("recorded %+v", listed.JSON200)
			}
		})
	}
}

// Safety: private targets are stored with the workload and every claim of its
// instance gets them. Any other address is refused, and nothing is recorded.
func TestPrivateTargets(t *testing.T) {
	t.Parallel()

	srv := start(t)

	for _, bad := range []string{"8.8.8.8:53", "127.0.0.1:80", "10.0.0.5:0", "10.0.0.5:70000"} {
		given := spec()
		given.AllowPrivate = &[]string{"10.0.0.5:5432", bad}

		_, err := srv.people.CreateWorkloadWithResponse(t.Context(), given)
		if code(err) != invalidRequest || !strings.Contains(err.Error(), "allowPrivate") {
			t.Errorf("%s: %v", bad, err)
		}
	}

	listed, err := srv.people.ListWorkloadsWithResponse(t.Context(), nil)
	if err != nil {
		panic(err)
	}

	if listed.JSON200.Total != 0 {
		t.Fatalf("recorded %+v", listed.JSON200)
	}

	want := []string{"10.0.0.5:5432", "172.16.0.9:443"}
	given := spec()
	given.AllowPrivate = &want

	created, err := srv.people.CreateWorkloadWithResponse(t.Context(), given)
	if err != nil {
		panic(err)
	}

	workload := created.JSON201
	if workload.Spec.AllowPrivate == nil || !slices.Equal(*workload.Spec.AllowPrivate, want) {
		t.Errorf("created %+v", workload.Spec)
	}

	claim := srv.offered(t, workload)
	srv.prepare(t, workload, claim)

	for range 2 { // A repeated claim gets the same.
		receipt := srv.claim(t, workload.FirstInstanceID, claim)
		if receipt.AllowPrivate == nil || !slices.Equal(*receipt.AllowPrivate, want) {
			t.Errorf("receipt %+v", receipt)
		}
	}
}
