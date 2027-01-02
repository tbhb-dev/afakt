// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// A worker that starts again between its claim and its boot. The test goes the
// whole way: the worker's records of the instance, the supervisor's program, the
// server's check of the request for credentials on the workload API, the workload
// proxy, and the command's exit. Only the machine and its guest are stand-ins.

import (
	"bytes"
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/hypervisortest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

const (
	restartFixture = "restart-test-supervisor"
	// restartProxy is the file beside the fixture that names the proxy's program,
	// and restartSeen the one where its guest writes what each boot got.
	restartProxy = "proxy"
	restartSeen  = "seen"

	// restartStarted is what the stand-in writes when a machine starts, restartKey the
	// key that its supervisor got, and restartKept says that the supervisor kept it.
	restartStarted = "started"
	restartKey     = "host-key"
	restartKept    = "host-key-kept"
	restartPrompt  = "a prompt"
	restartProject = "project_01kc000000e008000000000001"
	restartWorker  = "worker_01kc000000e008000000000004"
	restartLimit   = 30 * time.Second
)

// seen is what one boot of the guest got: the container, and the input up to its
// end.
type seen struct {
	Env   []string `json:"env"`
	CA    bool     `json:"ca"`
	Input string   `json:"input"`
	Ends  int      `json:"ends"`
}

// restartCase is a boot after the restart, and whether its command runs.
type restartCase struct {
	token, stopped bool
	run            int64 // Of the worker's program at the boot.
	ran            bool
}

// The agent of a worker that has started again gets its prompt once, with and
// without a credential. A run from before the restart and a stopped instance stay
// refused, and no command runs for them.
func TestSuperviseAfterWorkerRestart(t *testing.T) {
	t.Parallel()
	needsUnixPaths(t)

	for name, test := range map[string]restartCase{
		"the new run with a credential":     {token: true, stopped: false, run: 2, ran: true},
		"the new run without one":           {token: false, stopped: false, run: 2, ran: true},
		"the run before with a credential":  {token: true, stopped: false, run: 1, ran: false},
		"the run before without one":        {token: false, stopped: false, run: 1, ran: false},
		"a stopped claim with a credential": {token: true, stopped: true, run: 2, ran: false},
		"a stopped claim without one":       {token: false, stopped: true, run: 2, ran: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			verifyRestart(t, test)
		})
	}
}

func verifyRestart(t *testing.T, test restartCase) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), restartLimit)
	t.Cleanup(cancel)

	world := newRestart(ctx, t, test.token)
	instance := world.claimAndRestart(ctx, 2)

	if test.stopped {
		// The worker hasn't heard of the stop yet.
		err := world.reports.StopInstance(ctx, restartProject, world.created.WorkloadID,
			world.created.InstanceID, time.Second)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := world.worker.RunInstance(ctx, instance, test.run, always, world.reissue(test.run))

	switch {
	case test.run == 1:
		world.expectNoBoot(ctx, err)

		return
	case !test.ran:
		world.expectRefusal(ctx, err)

		return
	case err != nil:
		t.Fatal(err, world.log())
	}

	world.expectExit(ctx, test.token)

	// The attempt is stored, so a later pass boots nothing.
	err = world.worker.RunInstance(ctx, instance, test.run, always, world.reissue(test.run))
	if err != nil || len(world.boots()) != 1 {
		t.Fatalf("booted again: %v, %+v", err, world.boots())
	}
}

// A new worker takes a supervisor over while the server answers its boot's request
// for credentials, before the server has saved the new run and after it. The request
// has no run, so the boot gets them and runs its command.
func TestSuperviseTakenOverDuringTheBoot(t *testing.T) {
	t.Parallel()
	needsUnixPaths(t)

	for name, saved := range map[string]bool{"unsaved run": false, "saved run": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), restartLimit)
			t.Cleanup(cancel)

			world := newRestart(ctx, t, true)
			instance := world.claimAndRestart(ctx, 1)

			const nextRun = 2

			t.Cleanup(func() {
				world.stopSupervisor(context.WithoutCancel(ctx), instance, nextRun)
			})

			first, stop := context.WithCancel(ctx)
			t.Cleanup(stop)

			world.tokens.read = func() {
				stop() // The first worker ends, during its boot.

				err := world.worker.Adopt(ctx, instance, nextRun)
				if err == nil && saved {
					report := world.report
					report.Run = nextRun
					report.Instances = []workloads.InstanceReport{instance.Entry()}
					_, err = world.reports.Report(ctx, report)
				}

				if err != nil {
					t.Error(err)
				}
			}

			err := world.worker.RunInstance(first, instance, 1, always, world.reissue(1))
			if !errors.Is(err, context.Canceled) {
				t.Fatal(err, world.log())
			}

			world.expectExit(ctx, true)
		})
	}
}

func (world *restart) stopSupervisor(ctx context.Context, instance workloads.Folder, run int64) {
	world.t.Helper()

	err := world.worker.Stop(ctx, instance, run, 0)
	if err != nil {
		world.t.Error(err)
	}
}

// reissue is the worker's request for a token of the instance in this run: the
// server's own rule says whether it gets one.
func (world *restart) reissue(run int64) vmprovider.Reissue {
	return func(ctx context.Context) (handover.Access, error) {
		_, err := world.claims.Vouch(ctx, restartWorker, run, world.created.InstanceID)
		if err != nil {
			return handover.Access{}, err
		}

		return world.api, nil
	}
}

// expectNoBoot fails unless nothing booted, without a supervisor and without a
// reason to end that the worker stored itself.
func (world *restart) expectNoBoot(ctx context.Context, err error) {
	world.t.Helper()

	after := world.folder(ctx)
	if err != nil || after.Marker || after.Cause != nil || after.Held ||
		len(world.boots()) != 0 {
		world.t.Fatalf("%v, %+v, %+v", err, after, world.boots())
	}
}

func always(context.Context) bool { return true }

// restart is a server with one claimed instance, and the worker that claimed it.
type restart struct {
	t       *testing.T
	dir     string // Of the fixture's program.
	reports *app.ReportService
	claims  app.Claims
	content *app.ContentService
	created workloads.CreatedWorkload
	report  workloads.Report
	worker  vmprovider.Provider
	// api is what a supervisor gets for the server's workload API.
	api    handover.Access
	tokens fixtureTokens
	// wrong changes what the server signs for a supervisor, or is nil.
	wrong wrongAnswer
}

// wrongAnswer gives the authority, the IDs and the key of a certificate that the server
// signs, in place of the right ones.
type wrongAnswer func(
	*spiffetest.Authority, []string, crypto.PublicKey,
) (*spiffetest.Authority, []string, crypto.PublicKey)

func newRestart(ctx context.Context, t *testing.T, token bool) *restart {
	t.Helper()

	opened, err := sqlite.Open(ctx, sqlitetest.Path(t), store.Migrations())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = opened.Close() })

	var deps app.Deps

	server := storetest.NewServer(opened)
	deps.Store = server.Store
	// As every worker does before it reports.
	err = server.Enroll(ctx, restartWorker, "studio")
	if err != nil {
		t.Fatal(err)
	}

	deps.Content = &inputObjects{mu: sync.Mutex{}, stored: map[string][]byte{}}

	// Keep the folder path short so that sockets inside it fit on macOS and Linux.
	dir, err := os.MkdirTemp("/tmp", "afakt-")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	world := new(restart)
	world.t, world.dir = t, dir
	deps.CredentialTokens = &world.tokens
	world.reports, world.claims = app.NewReportService(deps, "test"), app.NewClaims(deps)
	world.content = app.NewContentService(deps, restartProject, time.Now)
	world.worker = world.provider()
	world.create(ctx, token)
	world.serveWorkloadAPI(ctx)

	return world
}

// provider is the worker's side: its folders, the images of the offline machine,
// and the program of its supervisors.
func (world *restart) provider() vmprovider.Provider {
	world.t.Helper()

	self, err := os.Executable()
	if err != nil {
		world.t.Fatal(err)
	}

	var worker vmprovider.Provider

	worker.Binary = filepath.Join(world.dir, restartFixture)
	worker.State, worker.Assets = filepath.Join(
		world.dir,
		"state",
	), filepath.Join(
		world.dir,
		"assets",
	)
	worker.Logs, worker.Sockets = filepath.Join(world.dir, "logs"), filepath.Join(world.dir, "s")
	worker.Managed = true

	err = errors.Join(
		os.Symlink(self, worker.Binary),
		os.WriteFile(filepath.Join(world.dir, restartProxy), []byte(realProxy(world.t, "")), 0o600),
		os.MkdirAll(filepath.Join(worker.Assets, "oci", "blobs", "sha256"), 0o700),
		vmprovider.PrepareDisks(worker.Assets),
	)
	for _, name := range []string{"kernel", "initrd", "base"} {
		err = errors.Join(err, os.WriteFile(filepath.Join(worker.Assets, name), nil, 0o600))
	}

	if err != nil {
		world.t.Fatal(err)
	}

	return worker
}

// serveWorkloadAPI serves the server's own workload API over TLS, with its one
// check of a caller, the records, and a stand-in for the check of a token's signature.
func (world *restart) serveWorkloadAPI(ctx context.Context) {
	world.t.Helper()

	authority := spiffetest.NewAuthority(world.t, workloadapitest.Domain)
	stand := restartAuthority{world: world, authority: authority}

	handler, err := workloadapi.New(workloadapi.Deps{
		Log: slog.New(slog.DiscardHandler),
		API: &workloadapi.API{
			Proofs: stand, Instances: world.claims, Requests: stand, Models: stand,
			Authority: stand, VouchClock: time.Now,
		},
	})
	if err != nil || handler == nil {
		world.t.Fatal(err)

		return
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	port := freePort(ctx, world.t)
	certificate := authority.Server(world.t)
	server := httpserver.New(slog.New(slog.DiscardHandler), mux, httpserver.Options{
		Addresses: []string{port}, Caller: handler.Caller,
		TLS: spiffe.WorkloadAPIConfig(
			func() (*tls.Certificate, error) { return certificate, nil },
		),
	})

	// The server ends with the test, after the context of the test's own work.
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))

	err = server.Start(ctx)
	if err != nil {
		stop()
		world.t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- server.Run(ctx) }()

	world.t.Cleanup(func() {
		stop()

		err := <-done
		if err != nil {
			world.t.Error(err)
		}
	})

	world.api = workloadapitest.AccessTo(world.t, authority, "https://"+port)
}

func freePort(ctx context.Context, t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return "" // For the nil analyzer.
	}

	address := listener.Addr().String()

	err = listener.Close()
	if err != nil {
		t.Fatal(err)
	}

	return address
}

// restartAuthority takes the supervisor's made-up token for one of the workload's
// first instance, and signs a certificate of the workload. It signs no token.
type restartAuthority struct {
	world     *restart
	authority *spiffetest.Authority
}

func (a restartAuthority) Token(
	_ context.Context, authorization secrets.Bytes, _ identity.Audience,
) (workloadapi.Proof, error) {
	if string(authorization.Reveal()) != "Bearer "+workloadapitest.Token {
		return workloadapi.Proof{}, workloadapi.ErrProofRefused
	}

	return workloadapi.Proof{
		WorkloadID: a.world.created.WorkloadID, Instance: 1, VouchedAt: time.Now(),
	}, nil
}

func (restartAuthority) WorkloadToken(
	context.Context, identity.WorkloadToken,
) (identity.Token, error) {
	return identity.Token{}, errNotSigned
}

func (a restartAuthority) WorkloadCertificate(
	_ context.Context, workloadID string, request secrets.Bytes,
) (*x509.Certificate, error) {
	block, _ := pem.Decode(request.Reveal())
	if block == nil {
		return nil, errNotSigned
	}

	parsed, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, errNotSigned
	}

	signer, public := a.authority, parsed.PublicKey
	names := []string{"spiffe://" + workloadapitest.Domain + "/workload/" + workloadID}

	if a.world.wrong != nil {
		signer, names, public = a.world.wrong(signer, names, public)
	}

	return signer.IssueFor(a.world.t, public, names), nil
}

func (a restartAuthority) TrustBundle(context.Context) ([]byte, error) {
	return a.authority.Bundle(a.world.t).Marshal()
}

var errNotSigned = errors.New("this stand-in signs nothing")

// No instance ends while one of its requests is open here.
func (restartAuthority) EnterRequest(ctx context.Context, _ string) (context.Context, func()) {
	return ctx, func() {}
}

// These tests send no model requests.
func (restartAuthority) ServeModelRequest(http.ResponseWriter, *http.Request, string, string) {}

func (restartAuthority) RefuseModelRequest(http.ResponseWriter, int, string, string) {}

// image writes the workload's image into the assets, and returns its digest.
func (world *restart) image() string {
	world.t.Helper()

	layout := filepath.Join(world.worker.Assets, "oci")
	put := func(mediaType string, data []byte) ocispec.Descriptor {
		sum := digest.FromBytes(data)

		err := os.WriteFile(filepath.Join(layout, "blobs", "sha256", sum.Encoded()), data, 0o600)
		if err != nil {
			world.t.Fatal(err)
		}

		var descriptor ocispec.Descriptor

		descriptor.MediaType, descriptor.Digest, descriptor.Size = mediaType, sum, int64(len(data))

		return descriptor
	}
	encode := func(value any) []byte {
		data, err := json.Marshal(value)
		if err != nil {
			world.t.Fatal(err)
		}

		return data
	}

	layer := put(ocispec.MediaTypeImageLayer, vmimagetest.Tar(world.t, []vmimagetest.File{
		{Name: "tool", Data: "test content"},
	}))

	var image ocispec.Image

	image.OS, image.Architecture = "linux", runtime.GOARCH
	image.RootFS = ocispec.RootFS{Type: "layers", DiffIDs: []digest.Digest{layer.Digest}}

	var manifest ocispec.Manifest

	manifest.SchemaVersion, manifest.MediaType = 2, ocispec.MediaTypeImageManifest
	manifest.Config = put(ocispec.MediaTypeImageConfig, encode(image))
	manifest.Layers = []ocispec.Descriptor{layer}

	named := put(ocispec.MediaTypeImageManifest, encode(manifest))

	var index ocispec.Index

	index.SchemaVersion, index.Manifests = 2, []ocispec.Descriptor{named}

	err := os.WriteFile(filepath.Join(layout, ocispec.ImageIndexFile), encode(index), 0o600)
	if err != nil {
		world.t.Fatal(err)
	}

	return named.Digest.String()
}

// create stores the prompt, reports the worker's first run, and makes a
// workload whose instance the server reserves for it.
func (world *restart) create(ctx context.Context, token bool) {
	world.t.Helper()

	input, err := world.content.StoreInput(ctx, int64(len(restartPrompt)),
		domain.Digest([]byte(restartPrompt)), bytes.NewReader([]byte(restartPrompt)))
	if err != nil {
		world.t.Fatal(err)
	}

	report := &world.report
	report.ID, report.Name, report.Version = restartWorker, "studio", "test"
	report.OS, report.Architecture, report.Run, report.Sequence = "linux", "amd64", 1, 1
	report.Complete = true
	report.Allocatable = workloads.WorkerResources{CPUs: 4, MemoryBytes: 16 << 30, Workloads: 1}

	_, err = world.reports.Report(ctx, *report)
	if err != nil {
		world.t.Fatal(err)
	}

	request := workloads.CreateWorkloadRequest{
		ProjectID: restartProject, Name: "demo", RequestKey: "key", TTL: time.Hour,
		Spec: workloads.JobSpec{
			Type: "job", Resources: workloads.JobResources{VCPUs: 1, Memory: "1GiB"},
			Containers: []workloads.JobContainer{{
				Name: containerCreate().Name, Image: "alpine@" + world.image(),
				Command: []string{"agent"}, StdinContent: &input,
			}},
			LLMProfile: "", Credentials: nil, Workspace: nil,
		},
	}
	if token {
		request.Spec.Credentials = []workloads.CredentialReference{{
			Name: "forge",
			GitHubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
				SecretName: "demo-token",
			},
			Placeholder: nil,
		}}
	}

	world.created, err = world.reports.CreateWorkload(ctx, request)
	if err != nil {
		world.t.Fatal(err)
	}
}

// claimAndRestart has the worker claim the instance in its first run, and stops it
// before the boot. Its run, 2 after a restart, registers, gets the prompt, and finds
// the instance due to boot.
func (world *restart) claimAndRestart(ctx context.Context, run int64) workloads.Folder {
	world.t.Helper()

	answer, err := world.reports.Answer(ctx, world.report)
	if err != nil || len(answer.Reserved) != 1 {
		world.t.Fatal(err, answer.Reserved)
	}

	claim := workloads.Claim{
		InstanceID: world.created.InstanceID, WorkerID: restartWorker, Run: 1,
		Reservation: answer.Reserved[0].Reservation,
	}

	needs, err := world.claims.Preparation(ctx, claim)
	if err == nil {
		intent := workloads.Intent{Claim: claim, Preparation: needs}
		intent.Run = 0
		err = world.worker.Intend(intent)
	}

	if err != nil {
		world.t.Fatal(err)
	}

	claimed, err := world.claims.Claim(ctx, claim)
	if err == nil {
		err = world.worker.Received(world.folder(ctx), claimed)
	}

	if err != nil {
		world.t.Fatal(err)
	}

	claim.Run = run
	report := world.report
	report.Run, report.Sequence = claim.Run, 1
	report.Instances = []workloads.InstanceReport{{
		ID: claim.InstanceID, Reservation: claim.Reservation, Phase: workloads.PhasePreparing,
		StartedAt: time.Time{}, Progress: nil,
	}}

	_, err = world.reports.Report(ctx, report)
	if err != nil {
		world.t.Fatal(err)
	}

	data, err := world.content.ReadInput(ctx, claim)
	if err == nil {
		err = world.worker.Input(world.folder(ctx), data)
	}

	if err != nil {
		world.t.Fatal(err)
	}

	return world.folder(ctx)
}

func (world *restart) folder(ctx context.Context) workloads.Folder {
	world.t.Helper()

	found := world.worker.Instances(ctx)
	if len(found.Unread) != 0 || len(found.Instances) != 1 {
		world.t.Fatalf("instances %+v, unread %v", found.Instances, found.Unread)
	}

	return found.Instances[0]
}

// boots is what the guest of each boot got.
func (world *restart) boots() []seen {
	world.t.Helper()

	folder, err := os.OpenRoot(world.dir)
	if err != nil {
		world.t.Fatal(err)
	}

	defer func() { _ = folder.Close() }()

	boots := []seen{}

	data, err := folder.ReadFile(restartSeen)
	if errors.Is(err, fs.ErrNotExist) {
		return boots
	}

	if err != nil {
		world.t.Fatal(err)
	}

	for line := range bytes.Lines(data) {
		var boot seen

		err = json.Unmarshal(line, &boot)
		if err != nil {
			world.t.Fatal(err)
		}

		boots = append(boots, boot)
	}

	return boots
}

// log is what the supervisor and its proxy wrote.
func (world *restart) log() string {
	var text strings.Builder

	world.readSmall(world.worker.Logs, func(data []byte) { _, _ = text.Write(data) })

	return text.String()
}

// readSmall gives see each file below dir that isn't a disk.
func (world *restart) readSmall(dir string, see func(data []byte)) {
	world.t.Helper()

	const recordSize = 1 << 20

	root, err := os.OpenRoot(dir)
	if err != nil {
		world.t.Fatal(err)
	}

	defer func() { _ = root.Close() }()

	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}

		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("look at %s: %w", path, err)
		}

		if info.Size() > recordSize {
			return nil
		}

		data, err := root.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}

		see(data)

		return nil
	})
	if err != nil {
		world.t.Fatal(err)
	}
}

// expectRefusal fails unless the server refused the request for credentials, and
// no command ran.
func (world *restart) expectRefusal(ctx context.Context, err error) {
	world.t.Helper()

	after := world.folder(ctx)
	if err == nil || after.Marker || len(world.boots()) != 0 {
		world.t.Fatalf("%v, %+v, %+v", err, after, world.boots())
	}

	const refused = "(HTTP " // Of the supervisor's error.

	log := world.log()
	if !strings.Contains(log, refused+strconv.Itoa(http.StatusConflict)) {
		world.t.Fatalf("no refusal in the log: %s", log)
	}
}

// awaitExit returns the instance once its command has exited.
func (world *restart) awaitExit(ctx context.Context) workloads.Folder {
	world.t.Helper()

	after := world.folder(ctx)
	for after.ExitCode == nil || after.Held {
		select {
		case <-ctx.Done():
			world.t.Fatal(ctx.Err(), world.log())
		case <-time.After(10 * time.Millisecond):
		}

		after = world.folder(ctx)
	}

	return after
}

// expectExit waits for the command's exit, and fails unless it got the whole
// prompt, once, and the token only as far as the workload has one.
func (world *restart) expectExit(ctx context.Context, token bool) {
	world.t.Helper()

	after := world.awaitExit(ctx)

	boots := world.boots()
	if after.ExitCode == nil || *after.ExitCode != 7 || len(boots) != 1 ||
		boots[0].Input != restartPrompt || boots[0].Ends != 1 {
		world.t.Fatalf("exit %v, boots %+v", after.ExitCode, boots)

		return
	}

	// Only a supervisor that got a credential from the server sets the guest up for it.
	github := slices.Contains(boots[0].Env, "GIT_SSL_CAINFO="+workloads.GuestCABundlePath)
	if github != token || boots[0].CA != token {
		world.t.Errorf("with a token: %t, got %+v", token, boots[0])
	}

	// Nothing of the credential or of the supervisor's token is in the worker's
	// records and logs.
	world.readSmall(world.dir, func(data []byte) {
		if leaks(data) || bytes.Contains(data, []byte(workloadapitest.Token)) {
			world.t.Error(errFixtureSecret)
		}
	})
}

// fixtureTokens stands in for the secrets module.
type fixtureTokens struct{ read func() } // read, if set, runs as a token is read.

func (f fixtureTokens) GitHubToken(
	context.Context, string, string,
) (workloads.CredentialToken, error) {
	if f.read != nil {
		f.read()
	}

	return workloads.NewCredentialToken(testToken), nil
}

func (fixtureTokens) CheckGitHubPlaceholder(context.Context, string, string) error { return nil }

// No spec of these tests asks for a placeholder.
func (fixtureTokens) GitHubPlaceholder() string { return "" }

// inputObjects is an object store in memory.
type inputObjects struct {
	mu     sync.Mutex
	stored map[string][]byte
}

func (o *inputObjects) Put(_ context.Context, name string, data []byte) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.stored[name] = bytes.Clone(data)

	return "1", nil
}

func (o *inputObjects) Get(_ context.Context, name, _ string, _ int64) ([]byte, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.stored[name], nil
}

func (*inputObjects) Remove(context.Context, string, string) error { return nil }

func (*inputObjects) RemoveLeftovers(context.Context, string, time.Time, app.Recorded) error {
	return nil
}

// restartMachine is a machine whose guest turns it off once it has saved.
type restartMachine struct {
	listener net.Listener
	exited   chan workloads.VMExit
}

func (m *restartMachine) Guest() net.Listener             { return m.listener }
func (m *restartMachine) Exited() <-chan workloads.VMExit { return m.exited }
func (m *restartMachine) Destroy(context.Context) error   { return nil }

func (m *restartMachine) turnOff() {
	select {
	case m.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}:
	default:
	}
}

type restartGuest struct {
	*testGuest

	machine *restartMachine
}

func (g restartGuest) Shutdown(ctx context.Context, grace time.Duration) ([]string, error) {
	defer g.machine.turnOff()

	return g.testGuest.Shutdown(ctx, grace)
}

// runRestartSupervisor is the supervisor's program, with a stand-in for the
// machine and its guest.
func runRestartSupervisor() error {
	dir := filepath.Dir(os.Args[0])

	folder, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the fixture's folder: %w", err)
	}

	defer func() { _ = folder.Close() }()

	proxy, err := folder.ReadFile(restartProxy)
	if err != nil {
		return err
	}

	listener, err := new(net.ListenConfig).Listen(
		context.Background(), "unix", filepath.Join(dir, "guest"),
	)
	if err != nil {
		return fmt.Errorf("listen for the guest: %w", err)
	}

	defer func() { _ = listener.Close() }()

	machine := &restartMachine{listener: listener, exited: make(chan workloads.VMExit, 1)}
	supervise := func(ctx context.Context, boot vmprovider.Boot) (vmprovider.Session, error) {
		err := standInGuest(ctx, folder, machine)
		if err == nil {
			err = noteBootFiles(folder, boot)
		}

		if err != nil {
			return nil, err
		}

		session, err := Supervisor{
			Proxy: string(proxy), Stderr: os.Stderr, OutputDir: "", DrainLimit: 0,
		}.Supervise(ctx, boot)

		err = errors.Join(err, noteKeptKey(folder, boot))
		if err != nil {
			machine.turnOff()
		}

		return session, err
	}

	// The provider asks for the driver only to start a machine.
	return vmprovider.Serve(supervise, func(string) hypervisor.Driver {
		if folder.WriteFile(restartStarted, nil, 0o600) != nil {
			return hypervisor.None{}
		}

		return hypervisortest.Driver{None: hypervisor.None{}, Machine: machine}
	})
}

// standInGuest connects a guest to the boot, which knows its host by the boot files
// that the supervisor wrote. Its command exits with 7 once its input has ended, after
// the guest has noted what it got.
func standInGuest(
	ctx context.Context, folder *os.Root, machine *restartMachine,
) error {
	written, err := os.ReadFile(filepath.Join("boot", "initrd.boot"))
	if err != nil {
		return err
	}

	// The first certificate and the one ID of the archive. PEM starts on a line of its own.
	block, _ := pem.Decode(written[max(0, bytes.Index(written, []byte("-----BEGIN"))):])
	_, named, found := bytes.Cut(written, []byte("spiffe://"))
	named, _, _ = bytes.Cut(named, []byte("\n"))

	if block == nil || !found {
		return errUnknown
	}

	host, err := guestcheck.Parse(pem.EncodeToMemory(block), []byte("spiffe://"+string(named)+"\n"))
	if err != nil {
		return err
	}

	fake := &testGuest{
		Operations:  nil,
		created:     make(chan workloads.GuestContainer, 1),
		started:     make(chan struct{}, 2),
		exited:      make(chan struct{}),
		output:      new(testOutput),
		input:       new(testInput),
		connections: make(chan *testConnection),
		accepted:    make(chan *testConnection, 1),
		workspace:   workloads.WorkspaceStatus{Commit: "", Branch: ""},
		refusal:     nil,
		hydrated:    make(chan workloads.GuestHydration, 1),
	}
	fake.input.ended = make(chan struct{})

	peer, err := new(net.Dialer).DialContext(ctx, "unix", machine.listener.Addr().String())
	if err != nil {
		return fmt.Errorf("connect the guest: %w", err)
	}

	handler, err := guestapi.New(
		guestapi.Deps{Guest: restartGuest{testGuest: fake, machine: machine}},
	)
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	go func() {
		_ = handler.Serve(ctx, peer, host, mux)
	}()

	go noteBoot(folder, fake)

	return nil
}

func noteBoot(folder *os.Root, fake *testGuest) {
	create := <-fake.created
	<-fake.input.ended

	note := seen{Env: create.Env, CA: create.CACertificate != "", Input: "", Ends: 0}
	note.Input, note.Ends = fake.input.read()

	data, err := json.Marshal(note)
	if err == nil {
		var file io.WriteCloser

		file, err = folder.OpenFile(restartSeen, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err == nil {
			_, err = file.Write(append(data, '\n'))
			err = errors.Join(err, file.Close())
		}
	}

	if err != nil {
		slog.Error("boot not noted", "reason", err)
	}

	close(fake.exited)
}
