// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworker

// The deletion of workloads, through the built command, a real server module and
// a real worker with its folders. Only the virtual machine and what runs in it
// are a stand-in: the supervisor is this test program, started by the worker.

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	workerhttp "go.tbhb.dev/afakt/internal/httpapi/worker"
	workloadshttp "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/local"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workeridentity"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	vmm "go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/hypervisortest"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

// TestMain is the supervisor of a stand-in virtual machine when the worker starts
// this program in the folder of a workload, without arguments.
func TestMain(m *testing.M) {
	_, err := os.Stat("spec")
	if len(os.Args) != 1 || err != nil {
		os.Exit(m.Run())
	}

	machine := &standInMachine{exited: make(chan workloads.VMExit, 1)}

	err = vmprovider.Serve(machine.supervise(), func(string) vmm.Driver {
		return hypervisortest.Driver{None: vmm.None{}, Machine: machine}
	})
	if err != nil {
		slog.Error("stand-in supervisor", "error", err)
		os.Exit(1)
	}

	os.Exit(0)
}

var errStandInBoot = errors.New("the stand-in virtual machine doesn't boot")

// standInMachine is a virtual machine and its session. Its command is one of
// "exit", "wait FILE" and "sleep", or "fail", with which it doesn't boot.
type standInMachine struct {
	//exhaustruct:optional
	control.Backend

	exited chan workloads.VMExit
	//exhaustruct:optional
	off sync.Once
	//exhaustruct:optional
	signaled chan struct{}
	//exhaustruct:optional
	signal sync.Once
}

func (*standInMachine) Guest() net.Listener                                     { return nil }
func (v *standInMachine) Exited() <-chan workloads.VMExit                       { return v.exited }
func (*standInMachine) Destroy(context.Context) error                           { return nil }
func (*standInMachine) Ended() <-chan struct{}                                  { return nil }
func (*standInMachine) Err() error                                              { return nil }
func (*standInMachine) Watch(ctx context.Context, _ time.Duration, _ io.Writer) { <-ctx.Done() }
func (*standInMachine) MainOutputDone() <-chan struct{}                         { return nil }
func (*standInMachine) Close()                                                  {}

func (v *standInMachine) Save(context.Context) error {
	v.off.Do(func() {
		v.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}
	})

	return nil
}

func (*standInMachine) Health(
	context.Context, guestv1.HealthParams,
) (guestv1.HealthResult, error) {
	return guestv1.HealthResult{UptimeMs: 10, ContainerdReady: new(true)}, nil
}

func (v *standInMachine) Signal(
	context.Context, guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	v.signal.Do(func() { close(v.signaled) })

	var result guestv1.SignalResult

	return result, nil
}

// supervise returns what starts the stand-in workload of the booted machine.
func (v *standInMachine) supervise() vmprovider.Supervise {
	return func(_ context.Context, boot vmprovider.Boot) (vmprovider.Session, error) {
		return v.start(boot)
	}
}

func (v *standInMachine) start(boot vmprovider.Boot) (*standInMachine, error) {
	v.signaled = make(chan struct{})

	if boot.Receipt.Command[0] == "fail" {
		return nil, errStandInBoot
	}

	boot.SignedIn()

	err := boot.Created()
	if err != nil {
		return nil, err
	}

	if boot.OnAttach != nil {
		boot.OnAttach()
	}

	err = errors.Join(os.WriteFile("stdout", []byte("started\n"), 0o600),
		os.WriteFile("stderr", nil, 0o600))
	if err != nil {
		return nil, err
	}

	boot.Ran()

	go v.run(boot)

	return v, nil
}

func (v *standInMachine) run(boot vmprovider.Boot) {
	command := boot.Receipt.Command

	for {
		select {
		case <-v.signaled:
			boot.Exited(143)

			return
		case <-time.After(20 * time.Millisecond):
		}

		done := command[0] == "exit"
		if command[0] == "wait" {
			_, err := os.Stat(command[1])
			done = err == nil
		}

		if done {
			boot.Exited(0)

			return
		}
	}
}

// standInHost is the worker's own folders, with this program as the supervisor
// that they start.
type standInHost struct {
	local.Server

	paths folders.Folders
	image string
}

func (h standInHost) Prepare(
	ctx context.Context, needs workloads.Preparation, progress func(int64),
) error {
	provider, err := h.provider()
	if err != nil {
		return err
	}

	return provider.Prepare(ctx, needs, progress)
}

func (h standInHost) Boot(
	ctx context.Context, instance workloads.Folder, run int64, room func(context.Context) bool,
) error {
	provider, err := h.provider()
	if err != nil {
		return err
	}

	return provider.RunInstance(ctx, instance, run, room)
}

func (h standInHost) provider() (vmprovider.Provider, error) {
	var provider vmprovider.Provider

	binary, err := os.Executable()
	if err != nil {
		return provider, errors.Join(err)
	}

	provider.Assets, provider.State, provider.Logs = h.paths.Assets, h.paths.State, h.paths.Logs
	provider.Cache, provider.Sockets, provider.Link = h.paths.Cache, h.paths.Runtime, h.paths.Link
	provider.Managed, provider.Binary, provider.VMImage = true, binary, h.image

	for _, folder := range []string{provider.State, provider.Cache, provider.Logs} {
		err = errors.Join(err, os.MkdirAll(folder, 0o700))
	}

	return provider, errors.Join(err, vmprovider.PrepareDisks(provider.Assets))
}

// objects is the server's object store, which outlives a server.
type objects struct {
	mu   sync.Mutex
	data map[string][]byte
}

func (o *objects) Put(_ context.Context, name string, data []byte) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.data[name] = bytes.Clone(data)

	return "1", nil
}

func (o *objects) Get(_ context.Context, name, _ string, _ int64) ([]byte, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.data[name], nil
}

func (*objects) Remove(context.Context, string, string) error { return nil }

func (*objects) RemoveLeftovers(context.Context, string, time.Time, app.Recorded) error {
	return nil
}

type noGrants struct{}

func (noGrants) GrantWorkload(context.Context, string, []string) (map[string]secrets.Data, error) {
	return nil, secrets.ErrNotFound
}

func (noGrants) CheckWorkloadPlaceholder(context.Context, string, string) error {
	return secrets.ErrNotAllowed
}

func (noGrants) WorkloadPlaceholder(secrets.Type) string { return "" }

// site is one computer with a server and a worker on it.
type site struct {
	folder string // Short, for the sockets.
	//exhaustruct:optional
	image string // The workload's.
	//exhaustruct:optional
	vmImage string
	content *objects
	//exhaustruct:optional
	log *slog.Logger

	//exhaustruct:optional
	module *afaktserver.Module // The server's, from its latest start.
	//exhaustruct:optional
	stopServer func()
	//exhaustruct:optional
	stopWorker func()
}

// shortFolder is a folder for sockets, whose path has a short limit that a
// test's own folder is over.
func shortFolder() (string, error) { return os.MkdirTemp("/tmp", "wd") }

func newSite(t *testing.T) *site {
	t.Helper()

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	here := &site{folder: folder, content: &objects{mu: sync.Mutex{}, data: map[string][]byte{}}}
	here.log = slog.New(slog.DiscardHandler)

	if testing.Verbose() {
		here.log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}

	registry := vmimagetest.New(t)
	_, repository, _ := strings.Cut(workloads.PrivateImage, "/")
	digested := publish(t, registry, repository)

	var fetcher vmimage.Fetcher

	fetcher.Cache, fetcher.Transport = here.worker("cache"), registry.Transport()

	_, err = fetcher.Image(t.Context(), registry.Host()+"/"+repository+"@"+digested,
		runtime.GOARCH, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	here.image = workloads.PrivateImage + "@" + digested
	here.vmImage = filepath.Join(folder, "next-"+runtime.GOARCH+".tar")

	err = os.WriteFile(here.vmImage, vmimagetest.Tar(t, vmimagetest.VMFiles(runtime.GOARCH)), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	here.startServer(t)
	here.startWorker(t)

	return here
}

// publish puts an image with one empty layer into registry, and returns the digest
// of its manifest.
func publish(t *testing.T, registry *vmimagetest.Registry, repository string) string {
	t.Helper()

	layer := vmimagetest.Tar(t, []vmimagetest.File{{Name: "hello", Data: "a file\n"}})

	var built ocispec.Image

	built.OS, built.Architecture = "linux", runtime.GOARCH
	built.RootFS.Type, built.RootFS.DiffIDs = "layers", []digest.Digest{digest.FromBytes(layer)}

	config, err := json.Marshal(built)
	if err != nil {
		t.Fatal(err)
	}

	manifest := registry.Manifest(t, registry.Put(ocispec.MediaTypeImageConfig, config),
		registry.Put(ocispec.MediaTypeImageLayer, layer))
	registry.Tag(repository, "latest", manifest)

	return manifest.Digest.String()
}

// worker is a path in the worker's data folder.
func (here *site) worker(name string) string { return filepath.Join(here.folder, "worker", name) }

func (here *site) socket() string { return filepath.Join(here.folder, "afakt.sock") }

func serve(
	t *testing.T, log *slog.Logger, mux *http.ServeMux, socket string, streams ...string,
) func() {
	t.Helper()

	served := httpserver.New(log, mux, httpserver.Options{
		Socket: socket, Runtime: filepath.Dir(socket), Streams: streams, Uncounted: streams,
	})

	err := served.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)

	go func() { ended <- served.Run(ctx) }()

	return func() {
		cancel()

		err := <-ended
		if err != nil {
			t.Error(err)
		}
	}
}

// startServer starts a server on the database of the site, which a later one
// reads again.
func (here *site) startServer(t *testing.T) {
	t.Helper()

	opened, err := sqlite.Open(context.Background(), filepath.Join(here.folder, "server.db"),
		afaktserver.Migrations())
	if err != nil {
		panic(err)
	}

	module, err := afaktserver.New(afaktserver.Deps{
		DB: opened.For("workloads"), DeploymentID: opened.DeploymentID, Secrets: noGrants{},
		Content: here.content, Project: "project_01kc000000e008000000000001", Version: "test",
		Log: here.log,
	})
	if err != nil {
		panic(err)
	}

	here.module = module

	forWorkers, err := workerhttp.NewHandler(workerhttp.Deps{Workloads: module, Log: here.log})
	if err != nil {
		panic(err)
	}

	forPeople, err := workloadshttp.New(workloadshttp.Deps{Workloads: module, Log: here.log})
	if err != nil {
		panic(err)
	}

	linkMux, apiMux := http.NewServeMux(), http.NewServeMux()
	forWorkers.RegisterHTTP(linkMux)
	forPeople.RegisterHTTP(apiMux)

	running, cancel := context.WithCancel(context.Background())
	ran := make(chan error, 1)

	go func() { ran <- module.Run(running) }()

	stopLink := serve(
		t,
		here.log,
		linkMux,
		filepath.Join(here.folder, "link.sock"),
		workerhttp.ReportRoute,
	)
	stopAPI := serve(t, here.log, apiMux, here.socket())

	here.stopServer = sync.OnceFunc(func() {
		cancel()

		err := <-ran
		if err != nil {
			t.Error(err)
		}

		stopLink()
		stopAPI()

		_ = opened.Close()
	})
	t.Cleanup(here.stopServer)
}

func (here *site) startWorker(t *testing.T) {
	t.Helper()

	wire, err := worker.New(sdk.Config{
		Address:   "",
		Socket:    filepath.Join(here.folder, "link.sock"),
		CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout:   30 * time.Second,
		MaxAnswer: 0,
	})
	if err != nil {
		panic(err)
	}

	var paths folders.Folders

	paths.Assets, paths.State = here.worker(""), here.worker("workloads")
	paths.Cache, paths.Logs = here.worker("cache"), here.worker("logs")
	paths.Runtime, paths.Link = here.worker("run"), filepath.Join(here.folder, "link.sock")

	host := standInHost{
		Folders: func(context.Context) (folders.Folders, error) { return paths, nil },
		VMImage: here.vmImage,
		paths:   paths, image: here.vmImage,
	}
	module := New(Deps{
		Name: "stand-in", Version: "test", Platform: programs.New().Platform(),
		Reserve: workloads.WorkerResources{CPUs: 0, MemoryBytes: 0, Workloads: 0},
		Log:     here.log,
		Open: func(ctx context.Context) (*app.Identity, error) {
			return workeridentity.Open(ctx, here.worker(""))
		},
		Computer:   computer{},
		Hypervisor: hypervisor{name: "cloud-hypervisor", ready: true},
		Faults:     workerFaults{},
		Folders:    host,
		Server:     workerapi.New(wire),
	})

	ctx, cancel := context.WithCancel(context.Background())
	ran := make(chan error, 1)

	go func() { ran <- module.Run(ctx) }()

	here.stopWorker = sync.OnceFunc(func() {
		cancel()

		err := <-ran
		if err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(here.stopWorker)
}

// command is the built afakt-next against the site's server.
func (here *site) command(args ...string) *exec.Cmd {
	binary := os.Getenv("AFAKT_NEXT_TEST_BIN")
	// Not exec.Command, which the linter refuses for a path in a variable.
	command := new(exec.Cmd)
	command.Path = binary
	command.Args = append([]string{binary, "--socket", here.socket(), "workload"}, args...)
	command.Env = []string{"HOME=" + here.folder}

	return command
}

func (here *site) next(t *testing.T, args ...string) (int, string) {
	t.Helper()

	command := here.command(args...)
	out, err := command.CombinedOutput()

	if command.ProcessState == nil {
		t.Fatalf("afakt-next %v: %v", args, err)
	}

	t.Logf("$ afakt-next workload %s (exit %d)\n%s",
		strings.Join(args, " "), command.ProcessState.ExitCode(), out)

	return command.ProcessState.ExitCode(), string(out)
}

// files lists what the worker and the supervisor hold for a workload, other than
// the log of a failed boot.
func (here *site) files(t *testing.T, workload string) []string {
	t.Helper()

	var provider vmprovider.Provider

	provider.State = here.worker("workloads")
	name := filepath.Base(provider.Folder(workload))

	var found []string

	err := filepath.WalkDir(here.worker(""), func(path string, _ fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return nil // A file that went while this looked.
		}

		if strings.Contains(path, name) && !strings.HasSuffix(path, ".failed.log") {
			found = append(found, path)
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()

	for end := time.Now().Add(45 * time.Second); !done(); {
		if time.Now().After(end) {
			t.Fatalf("still waiting for %s", what)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

func (here *site) create(t *testing.T, command ...string) string {
	t.Helper()

	status, out := here.next(
		t,
		append([]string{"create", "--image", here.image, "--"}, command...)...,
	)
	if status != 0 {
		t.Fatalf("create: %d %s", status, out)
	}

	return workloadID(t, out)
}

func workloadID(t *testing.T, text string) string {
	t.Helper()

	for word := range strings.FieldsSeq(text) {
		if strings.HasPrefix(word, "workload_") && !strings.HasPrefix(word, "workload_instance_") {
			return strings.Trim(word, `"'():,.`)
		}
	}

	t.Fatalf("no workload ID in %q", text)

	return ""
}

// ended waits until the workload's command has ended and the server knows.
func (here *site) ended(t *testing.T, workload string) {
	t.Helper()

	eventually(t, "the end of "+workload, func() bool {
		_, out := here.next(t, "view", workload)

		return strings.Contains(out, "Exited")
	})
}

func (here *site) deleted(t *testing.T, workload string) {
	t.Helper()

	eventually(
		t,
		"the files of "+workload+" to go",
		func() bool { return len(here.files(t, workload)) == 0 },
	)
	eventually(t, "the server to terminate "+workload, func() bool {
		_, out := here.next(t, "view", workload)

		return strings.Contains(out, "Terminated")
	})

	_, out := here.next(t, "list")
	if strings.Contains(out, workload) {
		t.Errorf("list has the deleted workload:\n%s", out)
	}
}

func (here *site) delete(t *testing.T, workload string) {
	t.Helper()

	status, out := here.next(t, "delete", workload)
	if status != 0 || out != workload+" (Terminated)\n" {
		t.Fatalf("delete: exit %d, %q", status, out)
	}

	// The command returns only once nothing is left.
	if left := here.files(t, workload); len(left) != 0 {
		t.Errorf("after delete, the worker still has %v", left)
	}
}

func TestDeleteRunningAndEnded(t *testing.T) {
	t.Parallel()

	here := newSite(t)

	running := here.create(t, "sleep")
	eventually(t, "the command to start", func() bool {
		_, out := here.next(t, "view", running)

		return strings.Contains(out, "Running")
	})

	if len(here.files(t, running)) == 0 {
		t.Fatal("a running workload has no files to delete")
	}

	here.delete(t, running)
	here.deleted(t, running)
	// A second delete succeeds and changes nothing.
	here.delete(t, running)

	ended := here.create(t, "exit")
	here.ended(t, ended)

	if len(here.files(t, ended)) == 0 {
		t.Fatal("an ended workload keeps no files")
	}

	here.delete(t, ended)
	here.deleted(t, ended)
}

func TestRunRemove(t *testing.T) {
	t.Parallel()

	here := newSite(t)

	status, out := here.next(t, "run", "--rm", "--image", here.image, "--", "exit")
	if status != 0 || out != "started\n" {
		t.Errorf("run --rm: exit %d, %q", status, out)
	}

	status, list := here.next(t, "list")
	if status != 0 || !strings.Contains(list, "No workloads.") {
		t.Errorf("run --rm left a workload: %d %s", status, list)
	}

	entries, err := os.ReadDir(here.worker("workloads"))
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			t.Errorf("run --rm left the folder %s", entry.Name())
		}
	}
}

// A killed run can't ask for anything. The server has the wish from the start.
func TestRunRemoveKilled(t *testing.T) {
	t.Parallel()

	here := newSite(t)
	release := filepath.Join(here.folder, "release")

	command := here.command("run", "--rm", "--image", here.image, "--", "wait", release)

	err := command.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = command.Process.Kill() })

	var workload string

	eventually(t, "a workload with files", func() bool {
		_, out := here.next(t, "list")
		if strings.Contains(out, "No workloads.") {
			return false
		}

		workload = workloadID(t, out)
		_, out = here.next(t, "view", workload)

		return strings.Contains(out, "Running") && len(here.files(t, workload)) > 0
	})

	err = command.Process.Kill()
	if err != nil {
		t.Fatal(err)
	}

	_ = command.Wait()

	err = os.WriteFile(release, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	here.deleted(t, workload)
}

// A delete that the worker doesn't hear of goes through once it's back, also
// after a restart of the server, and the workload stays deleted.
func TestDeleteWhileWorkerOff(t *testing.T) {
	t.Parallel()

	here := newSite(t)
	workload := here.create(t, "exit")
	here.ended(t, workload)
	here.stopWorker()

	status, out := here.next(t, "delete", workload)
	if status != 1 || !strings.Contains(out, "isn't deleted yet: the removal goes on until "+
		"the server has the output") {
		t.Fatalf("delete without a worker: exit %d, %q", status, out)
	}

	if len(here.files(t, workload)) == 0 {
		t.Fatal("the files went without the worker")
	}

	here.stopServer()
	here.startServer(t)
	here.startWorker(t)
	here.deleted(t, workload)

	here.stopWorker()
	here.stopServer()
	here.startServer(t)
	here.startWorker(t)
	here.delete(t, workload)
	here.deleted(t, workload)
}

// modes are those of a folder that keeps its files, and of one that lets them go,
// in that order.
func modes() (fs.FileMode, fs.FileMode) { return 0o500, 0o700 }

// lockFolder makes a folder with a file that can't be removed.
func lockFolder(t *testing.T, dir string) {
	t.Helper()

	closed, _ := modes()

	err := os.Mkdir(dir, 0o700)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "disk"), nil, 0o600)
	}

	if err == nil {
		err = os.Chmod(dir, closed)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// goesOn checks that a workload with files left stays Terminating, and that the
// worker's other work goes on beside them.
func (here *site) goesOn(t *testing.T, workload string) {
	t.Helper()

	_, out := here.next(t, "view", workload)
	if !strings.Contains(out, "Terminating") {
		t.Errorf("a workload with files left isn't Terminating:\n%s", out)
	}

	// The other work of the worker goes on beside the files that are left.
	status, out := here.next(t, "run", "--rm", "--image", here.image, "--", "exit")
	if status != 0 || out != "started\n" {
		t.Errorf("run --rm beside them: exit %d, %q", status, out)
	}
}

func TestDeleteFilesLeft(t *testing.T) {
	_, opened := modes()

	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root removes a file in a folder without write permission")
	}

	here := newSite(t)
	workload := here.create(t, "exit")
	here.ended(t, workload)

	var provider vmprovider.Provider

	provider.State = here.worker("workloads")
	dir := provider.Folder(workload)
	moved := filepath.Join(provider.State, ".deleted-"+filepath.Base(dir))
	locked := filepath.Join(dir, "locked")

	lockFolder(t, locked)
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(moved, "locked"), opened) })

	status, out := here.next(t, "delete", workload)
	want := "workload stopped, but not all its files were deleted: " + moved + " is still there: "

	if status != 1 || !strings.Contains(out, want) || !strings.Contains(out, "permission denied") ||
		!strings.Contains(out, "fix that, and run 'afakt-next workload delete "+workload+"'") {
		t.Fatalf("delete with a locked file: exit %d, %q", status, out)
	}

	here.goesOn(t, workload)

	err := os.Chmod(filepath.Join(moved, "locked"), opened)
	if err != nil {
		t.Fatal(err)
	}

	here.delete(t, workload)
	here.deleted(t, workload)
}

// Safety: the files of a workload that failed to start stay until somebody
// deletes it.
func TestFailedStartKeepsFiles(t *testing.T) {
	t.Parallel()

	here := newSite(t)
	workload := here.create(t, "fail")

	var provider vmprovider.Provider

	provider.State = here.worker("workloads")
	dir := provider.Folder(workload)

	// The worker records the server's answer to the end in the folder.
	eventually(t, "the server to take the end", func() bool {
		_, out := here.next(t, "view", workload)

		return strings.Contains(out, "Exited")
	})

	// The worker looks at its folders again and again. None of its looks may take them.
	time.Sleep(3 * time.Second)

	_, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("nobody asked, and the folder of the failed start is gone: %v", err)
	}

	here.delete(t, workload)
	here.deleted(t, workload)
}

// After the removal of its worker, nobody can say that a workload's files are
// gone, so delete doesn't report success.
func TestDeleteRemovedWorker(t *testing.T) {
	t.Parallel()

	here := newSite(t)
	workload := here.create(t, "exit")
	here.ended(t, workload)
	here.stopWorker()

	found, err := here.module.Directory().Get(t.Context(), "stand-in")
	if err != nil {
		t.Fatal(err)
	}

	_, err = here.module.Directory().
		Remove(t.Context(), found.Name, found.ID, found.Revision, true)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		status, out := here.next(t, "delete", workload)
		if status != 1 || !strings.Contains(out, "worker "+found.ID+" was removed") ||
			!strings.Contains(out, "may still be on its computer") {
			t.Fatalf("delete after the removal of the worker: exit %d, %q", status, out)
		}
	}

	if len(here.files(t, workload)) == 0 {
		t.Error("the files went without the worker")
	}
}
