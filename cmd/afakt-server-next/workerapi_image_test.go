// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A file of the private image goes to a worker over the worker API's TLS, after the
// handler's method has returned.

package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
	"go.tbhb.dev/afakt/sdk/go/worker"
	people "go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// imageLayerSize is more than a connection takes in before its reader does, so that
	// the server still has most of the file to send when the reader pauses.
	imageLayerSize = 16 << 20
	imageFirstRead = 64 << 10
	joinedArch     = "arm64" // What [joiner.joinBody] says.
)

// publishLargeImage puts a signed private image with one large layer into the stand-in
// registry, and returns the digests of its index and of that layer.
func publishLargeImage(t *testing.T, registry *vmimagetest.Registry) (string, string) {
	t.Helper()

	encoded := func(value any) []byte {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}

		return data
	}

	layer := registry.Put(ocispec.MediaTypeImageLayer, bytes.Repeat([]byte("a"), imageLayerSize))

	var index ocispec.Index

	index.SchemaVersion, index.MediaType = 2, ocispec.MediaTypeImageIndex

	// The server creates a workload only of an image for a joined worker's processor, and
	// the tests' own worker joins with one and reports another.
	for _, arch := range []string{joinedArch, testArch} {
		var built ocispec.Image

		built.OS, built.Architecture = testOS, arch

		entry := registry.Manifest(t,
			registry.Put(ocispec.MediaTypeImageConfig, encoded(built)), layer)

		var platform ocispec.Platform

		platform.OS, platform.Architecture = testOS, arch
		entry.Platform = &platform
		index.Manifests = append(index.Manifests, entry)
	}

	published := registry.Put(ocispec.MediaTypeImageIndex, encoded(index))
	registry.Sign(t, published, []byte("a signature"))

	return published.Digest.String(), layer.Digest.String()
}

// imageDownload is a joined worker that holds an instance of the private image, which
// the server has pulled. The worker has no file of it.
type imageDownload struct {
	server   *testServer
	member   *joiner
	client   *worker.Client // Keeps one connection, with the worker's certificate.
	instance string
	params   worker.GetInstanceImageFileParams
	layer    string // The digest of the large file.
}

func startImageDownload(t *testing.T) *imageDownload {
	t.Helper()

	site := vmimagetest.PrivateSite(t, testArch)
	index, layer := publishLargeImage(t, site.Registry)

	server := newTestServer(t)
	server.standIn = standInImage(site)
	server.start(server.workerAPIArgs()...)

	member := server.joined(standInName)
	wire := member.wire()
	instance := createImageWorkload(t, server, index)
	claim := offerTestInstance(t, wire, instance)

	eventually(t, "the server has the image", func() bool {
		pulled, err := wire.PullInstanceImageWithResponse(t.Context(), instance,
			worker.InstanceImageRequest{
				Run: claim.Run, Reservation: claim.Reservation, Architecture: testArch,
			})
		if err != nil || pulled == nil || pulled.JSON200 == nil {
			t.Fatalf("pull the image: %v", err)

			return false
		}

		return pulled.JSON200.Ready
	})

	return &imageDownload{
		server: server, member: member, client: connectedClient(t, member), instance: instance,
		params: worker.GetInstanceImageFileParams{
			Run: claim.Run, Reservation: claim.Reservation,
		},
		layer: layer,
	}
}

// createImageWorkload creates a workload of the private image, as a person does, and
// returns the ID of its instance.
func createImageWorkload(t *testing.T, server *testServer, index string) string {
	t.Helper()

	var spec people.WorkloadSpec

	spec.Type = people.WorkloadSpecTypeJob
	spec.Resources = people.WorkloadResources{Vcpus: 2, Memory: guestMemory}
	spec.Containers = []people.WorkloadContainer{{
		Name: mainContainer, Image: workloads.PrivateImage + "@" + index,
		Command: []string{"claude"}, Stdin: nil, StdinContent: nil,
	}}

	created, err := workloadsClient(t, server.apiSocket()).CreateWorkloadWithResponse(
		t.Context(), spec,
	)
	if err != nil || created == nil || created.JSON201 == nil {
		t.Fatalf("create a workload of the private image: %v", err)

		return ""
	}

	return created.JSON201.FirstInstanceID
}

// connectedClient is a client with the worker's certificate whose connection is open, so
// that a test can move the server's clock after it.
func connectedClient(t *testing.T, member *joiner) *worker.Client {
	t.Helper()

	client, err := worker.NewClient(member.server.address, worker.WithHTTPClient(member.held()))
	if err != nil || client == nil {
		t.Fatal(err)

		return new(worker.Client) // For the nil analyzer.
	}

	whoami, err := client.GetWhoami(t.Context())
	if err != nil || whoami == nil || whoami.StatusCode != http.StatusOK {
		t.Fatalf("ask who the worker is: %v", err)

		return client
	}

	_ = whoami.Body.Close()

	return client
}

// begin asks for the large file, and reads only its start.
func (d *imageDownload) begin(t *testing.T, into io.Writer) io.ReadCloser {
	t.Helper()

	answer, err := d.client.GetInstanceImageFile(t.Context(), d.instance, d.layer, &d.params)
	if err != nil || answer == nil {
		t.Fatalf("ask for the file: %v", err)

		return http.NoBody
	}

	t.Cleanup(func() { _ = answer.Body.Close() })

	if answer.StatusCode != http.StatusOK || answer.ContentLength != imageLayerSize {
		t.Fatalf("the answer has status %d and %d bytes", answer.StatusCode, answer.ContentLength)
	}

	read, err := io.CopyN(into, answer.Body, imageFirstRead)
	if err != nil {
		t.Fatalf("the file stops after %d of %d bytes: %v", read, imageLayerSize, err)
	}

	return answer.Body
}

// Liveness: a worker with a certificate and none of the image's files gets a whole one, also
// when it takes long enough for the server to check again that it's still there.
func TestWorkerAPIImageFile(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	download := startImageDownload(t)
	digest := sha256.New()
	body := download.begin(t, digest)

	time.Sleep(2 * time.Second)

	rest, err := io.Copy(digest, body)
	if err != nil || imageFirstRead+rest != imageLayerSize {
		t.Fatalf("got %d of %d bytes: %v", imageFirstRead+rest, imageLayerSize, err)
	}

	if got := fmt.Sprintf("sha256:%x", digest.Sum(nil)); !strings.EqualFold(got, download.layer) {
		t.Fatalf("the file has the digest %s, and not %s", got, download.layer)
	}
}

// Safety: no worker that's removed, or whose certificate has ended, gets the rest of a file
// that it's downloading.
func TestWorkerAPIImageFileCutOff(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	const left = 3 * time.Second // Of the certificate, when the download starts.

	for name, test := range map[string]struct {
		before, during func(*testing.T, *imageDownload)
	}{
		"the worker is removed": {
			before: func(*testing.T, *imageDownload) {},
			during: func(_ *testing.T, download *imageDownload) {
				download.server.forceRemove(download.member.id)
				time.Sleep(2 * time.Second)
			},
		},
		"the certificate ends": {
			before: func(t *testing.T, download *imageDownload) {
				t.Helper()

				certificate, err := x509.ParseCertificate(download.member.certificate.Certificate[0])
				if err != nil {
					t.Fatal(err)
				}

				download.server.clock.set(time.Until(certificate.NotAfter) - left)
			},
			during: func(*testing.T, *imageDownload) { time.Sleep(left + time.Second) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			download := startImageDownload(t)
			test.before(t, download)
			body := download.begin(t, io.Discard)
			test.during(t, download)

			rest, err := io.Copy(io.Discard, body)
			if err == nil || imageFirstRead+rest >= imageLayerSize {
				t.Fatalf("got %d of %d bytes: %v", imageFirstRead+rest, imageLayerSize, err)
			}
		})
	}
}
