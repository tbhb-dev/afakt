// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

// What create of a workload from the private image checks, over the real route, with a
// stand-in for the registry.

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	workloadshttp "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
	peoplesdk "go.tbhb.dev/afakt/sdk/go/workloads"
)

// The codes of the refusals, and what the text says to do about a token.
const (
	tokenMissing = "ImageTokenMissing"
	tokenRefused = "ImageTokenRefused"
	pullFailed   = "ImagePullFailed"
	storeToken   = "secret create github-packages-token"
)

// creating is a server with a stand-in for the registry and no instance yet.
type creating struct {
	*server

	module *afaktserver.Module
	site   *vmimagetest.Private
	grants *secretstest.WorkloadGrants
	log    *buffer
	cache  string
	index  ocispec.Descriptor // Of the private image.
	caller *atomic.Pointer[string]
}

// startCreating starts a server whose registry has the private image for arch.
func startCreating(t *testing.T, arch string) *creating {
	t.Helper()

	site := vmimagetest.PrivateSite(t, arch)
	grants := secretstest.NewWorkloadGrants()
	grants.AddImageToken(project, vmimagetest.PrivateToken)

	logged, cache := new(buffer), t.TempDir()
	log := slog.New(slog.NewTextHandler(logged, nil))
	module, _ := run(t, log, grants, cache, signatures{err: nil}, site)

	handler, err := workloadshttp.New(workloadshttp.Deps{Workloads: module, Log: log})
	if err != nil {
		panic(err)
	}

	forWorkers := workerRoutes(module, log)

	workerMux, apiMux := http.NewServeMux(), http.NewServeMux()
	forWorkers.RegisterHTTP(workerMux)
	handler.RegisterHTTP(apiMux)

	callerID := new(atomic.Pointer[string])
	asWorker := func(request *http.Request) (httpserver.Caller, error) {
		caller, err := httpserver.SocketUser(request)
		if id := callerID.Load(); id != nil {
			caller.ID = *id
		}

		return caller, err
	}

	link := serve(t, log, workerMux, "worker-api.sock", asWorker)
	api := serve(t, log, apiMux, "afakt.sock", nil)

	return &creating{
		server: connect(t, link, api), module: module, site: site, grants: grants, log: logged,
		cache: cache, index: site.Registry.Tagged(vmimagetest.PrivateRepo, "latest"),
		caller: callerID,
	}
}

// private is the reference of the private image with digest.
func private(digest string) string { return workloads.PrivateImage + "@" + digest }

// ask creates a workload from the image, and returns the server's refusal.
func (c *creating) ask(t *testing.T, image string) error {
	t.Helper()

	of := spec()
	of.Containers[0].Image = image

	created, err := c.people.CreateWorkloadWithResponse(t.Context(), of)
	if err == nil && created.JSON201 == nil {
		t.Fatalf("no workload and no refusal: %+v", created)
	}

	return err
}

func (c *creating) count(t *testing.T) int {
	t.Helper()

	var params peoplesdk.ListWorkloadsParams

	listed, err := c.people.ListWorkloadsWithResponse(t.Context(), &params)
	if err != nil || listed.JSON200 == nil {
		panic(err)
	}

	return listed.JSON200.Total
}

// refused fails unless err is the refusal with the code, whose text has the image and
// words, no secret, and nothing is recorded.
func (c *creating) refused(t *testing.T, err error, reason, image string, words ...string) {
	t.Helper()

	if code(err) != reason {
		t.Fatalf("got %v, want %s", err, reason)
	}

	for _, word := range append(words, image) {
		if !strings.Contains(err.Error(), word) {
			t.Errorf("the error lacks %q: %v", word, err)
		}
	}

	clean(t, "the error", err.Error())
	clean(t, "the log", c.log.String())

	if count := c.count(t); count != 0 {
		t.Errorf("%d workloads after the refusal", count)
	}
}

// otherProcessor is a CPU type that this computer doesn't have.
func otherProcessor() string {
	if runtime.GOARCH == "arm64" {
		return testArch
	}

	return "arm64"
}

// Safety: create refuses the private image that the server can't download, with its name and
// what to do, and records nothing. No token or signed address reaches the error.
func TestCreateRefusesImage(t *testing.T) {
	t.Parallel()

	// The stand-in's answer to a refusal quotes the credentials and the address.
	for name, test := range map[string]struct {
		set    func(*creating)
		reason string
		words  string
	}{
		"no token": {
			func(c *creating) { c.grants.Fail(secrets.ErrNoImageToken) },
			tokenMissing, storeToken,
		},
		"wrong token": {
			func(c *creating) { c.grants.AddImageToken(project, "another") },
			tokenRefused, storeToken,
		},
		"refused token": {
			func(c *creating) { c.site.Fail = atSignIn(http.StatusForbidden) },
			tokenRefused, storeToken,
		},
		"unreadable token": {
			func(c *creating) { c.grants.Fail(errors.ErrUnsupported) },
			pullFailed, "can't read its packages token",
		},
		"registry down": {
			func(c *creating) { c.site.Fail = atSignIn(http.StatusServiceUnavailable) },
			pullFailed, "needs a connection",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := startCreating(t, runtime.GOARCH)
			test.set(server)

			image := private(server.index.Digest.String())
			server.refused(t, server.ask(t, image), test.reason, image, test.words)
		})
	}

	t.Run("no such image", func(t *testing.T) {
		t.Parallel()

		server := startCreating(t, runtime.GOARCH)
		image := private("sha256:" + strings.Repeat("0", 64))

		server.refused(t, server.ask(t, image), "ImageNotFound", image)
	})
}

// Liveness: a registry that doesn't answer holds create for a few seconds only, and one that
// fails for a moment doesn't fail it.
func TestCreateRegistryTime(t *testing.T) {
	t.Parallel()

	t.Run("silent", func(t *testing.T) {
		t.Parallel()

		server := startCreating(t, runtime.GOARCH)
		// It asks for a sign-in, and never answers it.
		server.site.Fail = func(request *http.Request) int {
			if request.URL.Path != "/token" {
				return 0
			}

			<-request.Context().Done()

			return http.StatusServiceUnavailable
		}

		began := time.Now()
		image := private(server.index.Digest.String())
		server.refused(t, server.ask(t, image), pullFailed, image, "needs a connection")

		if took := time.Since(began); took > 8*time.Second {
			t.Errorf("create took %s", took)
		}
	})

	t.Run("one failure", func(t *testing.T) {
		t.Parallel()

		server := startCreating(t, runtime.GOARCH)
		failed := false
		server.site.Fail = func(request *http.Request) int {
			if failed || !strings.Contains(request.URL.Path, "/manifests/") {
				return 0
			}

			failed = true

			return http.StatusServiceUnavailable
		}

		err := server.ask(t, private(server.index.Digest.String()))
		if err != nil || !failed {
			t.Errorf("after one failure: %v", err)
		}
	})
}

// Safety: create refuses an image without a build for the processor of any worker, and says
// which processors the image and the workers have. It downloads no layer.
func TestCreateChecksProcessor(t *testing.T) {
	t.Parallel()

	// The index, and the manifest that it names, whose processor is in the configuration.
	for name, single := range map[string]bool{"index": false, "manifest": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := startCreating(t, otherProcessor())
			manifest, layer := server.site.Registry.Image(t, "other", otherProcessor())
			image := private(server.index.Digest.String())

			if single {
				image = private(manifest.Digest.String())
			}

			// Without a worker, nothing says that the image can't run.
			err := server.ask(t, image)
			if err != nil {
				t.Fatalf("without a worker: %v", err)
			}

			workerID := join(t, server.module.Joins(), "stand-in")
			server.caller.Store(&workerID)

			_, err = server.report(t.Context())
			check(t, err)

			server.mismatched(t, image)

			if slices.Contains(server.site.Registry.Downloads(), layer.Digest.String()) {
				t.Error("create downloaded a layer")
			}

			if files := cached(t, server.cache); len(files) != 0 {
				t.Errorf("create left %v in the cache", files)
			}
		})
	}
}

// mismatched fails unless create refuses the image for another processor than the worker's,
// with the processors of both, and records nothing.
func (c *creating) mismatched(t *testing.T, image string) {
	t.Helper()

	before := c.count(t)
	err := c.ask(t, image)

	if code(err) != "ImageProcessorMismatch" || c.count(t) != before {
		t.Fatalf("got %v", err)
	}

	for _, word := range []string{
		image, "the image has " + otherProcessor(), "the workers have " + runtime.GOARCH,
	} {
		if !strings.Contains(err.Error(), word) {
			t.Errorf("the error lacks %q: %v", word, err)
		}
	}
}

// Liveness: with the whole image in its cache, the server takes a workload while the
// registry doesn't answer. Safety: without one of the image's files, it doesn't.
func TestCreateFromCache(t *testing.T) {
	t.Parallel()

	fixture := startImages(t)
	check(t, fixture.prepare(t, t.TempDir(), nil))

	fixture.site.Fail = atSignIn(http.StatusServiceUnavailable)

	wanted := spec()
	wanted.Containers[0].Image = fixture.image

	created, err := fixture.people.CreateWorkloadWithResponse(t.Context(), wanted)
	if err != nil || created.JSON201 == nil {
		t.Fatalf("with the image in the cache: %v", err)
	}

	name := strings.TrimPrefix(fixture.layer, "sha256:")
	check(t, os.Remove(filepath.Join(fixture.cache, "blobs", name)))

	_, err = fixture.people.CreateWorkloadWithResponse(t.Context(), wanted)
	if code(err) != pullFailed {
		t.Errorf("without the layer in the cache: %v", err)
	}
}

// Safety: a repeated request keeps its IDs after the registry has begun to refuse the token,
// and still states the weaker isolation level of a worker.
func TestCreateRepeated(t *testing.T) {
	t.Parallel()

	server := startCreating(t, runtime.GOARCH)
	request := workloads.CreateWorkloadRequest{
		ProjectID: "", Name: "", RequestKey: "one", TTL: time.Hour,
		Spec: workloads.JobSpec{
			Type:      jobType,
			Resources: workloads.JobResources{VCPUs: 1, Memory: "1GiB"},
			Containers: []workloads.JobContainer{{
				Name: "main", Image: private(server.index.Digest.String()), Command: []string{},
				Stdin:        false,
				StdinContent: nil,
			}},
			LLMProfile: "", Credentials: nil, Workspace: nil,
		},
	}

	first, _, err := server.module.CreateWorkload(t.Context(), request)
	check(t, err)

	server.grants.Fail(secrets.ErrNoImageToken)

	var report workloads.Report

	report.ID, report.Version = join(t, server.module.Joins(), desktop), testVersion
	report.OS, report.Architecture, report.Run, report.Sequence = "windows", testArch, 1, 1
	report.IsolationLevel, report.NotReadyReason = workloads.HyperVGroup, "TakesNoLaunchesYet"

	_, err = server.module.Reports().Report(t.Context(), report)
	check(t, err)

	again, level, err := server.module.CreateWorkload(t.Context(), request)
	if err != nil || again.ID != first.ID {
		t.Errorf("a repeated request got %q, not %q: %v", again.ID, first.ID, err)
	}

	if level != workloads.HyperVGroup {
		t.Errorf("a repeated request states the level %q", level)
	}

	request.TTL++

	_, _, err = server.module.CreateWorkload(t.Context(), request)
	if !errors.Is(err, workloads.ErrWorkloadRequestConflict) {
		t.Errorf("the key with other values: %v", err)
	}
}
