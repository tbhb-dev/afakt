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
		return standInDriver{None: vmm.None{}, machine: machine}
	})
	if err != nil {
		slog.Error("stand-in supervisor", "error", err)
		os.Exit(1)
	}

	os.Exit(0)
}

type standInDriver struct {
	vmm.None

	machine *standInMachine
}

//nolint:ireturn // The stand-in driver hands the supervisor its fake machine.
func (d standInDriver) Start(context.Context, workloads.Machine) (vmm.VM, error) {
	return d.machine, nil
}

// standInMachine is a virtual machine and its session. Its command is one of
// "exit", "wait FILE" and "sleep".
type standInMachine struct {
	control.Backend

	exited   chan workloads.VMExit
	off      sync.Once
	signaled chan struct{}
	signal   sync.Once
}

func (*standInMachine) Guest() net.Listener                                    { return nil }
func (v *standInMachine) Exited() <-chan workloads.VMExit                      { return v.exited }
func (*standInMachine) Destroy(context.Context) error                          { return nil }
func (*standInMachine) Ended() <-chan struct{}                                 { return nil }
func (*standInMachine) Err() error                                             { return nil }
func (*standInMachine) Watch(ctx context.Context, _ time.Duration, _ io.Writer) { <-ctx.Done() }
func (*standInMachine) MainOutputDone() <-chan struct{}                        { return nil }
func (*standInMachine) Close()                                                 {}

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

func (h standInHost) provider() (vmprovider.Provider, error) {
	var provider vmprovider.Provider

	binary, err := os.Executable()
	if err != nil {
		return provider, err
	}

	provider.Assets, provider.State, provider.Logs = h.paths.Assets, h.paths.State, h.paths.Logs
	provider.Cache, provider.Sockets, provider.Link = h.paths.Cache, h.paths.Runtime, h.paths.Link
	provider.Managed, provider.Binary, provider.VMImage = true, binary, h.image

	for _, folder := range []string{provider.State, provider.Cache, provider.Logs} {
		err = errors.Join(err, os.MkdirAll(folder, 0o700))
	}

	return provider, errors.Join(err, vmprovider.PrepareDisks(provider.Assets))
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

// site is one computer with a server and a worker on it.
type site struct {
	folder  string // Short, for the sockets.
	image   string // The workload's.
	vmImage string
	content *objects
	log     *slog.Logger

	stopServer, stopWorker func()
}

func newSite(t *testing.T) *site {
	t.Helper()


	folder, err := os.MkdirTemp("/tmp", "wd")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	s := &site{folder: folder, content: &objects{data: map[string][]byte{}}}
	s.log = slog.New(slog.DiscardHandler)

	if testing.Verbose() {
		s.log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}

	registry := vmimagetest.New(t)
	_, repository, _ := strings.Cut(workloads.PrivateImage, "/")
	digested := publish(t, registry, repository)

	var fetcher vmimage.Fetcher

	fetcher.Cache, fetcher.Transport = s.worker("cache"), registry.Transport()

	_, err = fetcher.Image(t.Context(), registry.Host()+"/"+repository+"@"+digested,
		runtime.GOARCH, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	s.image = workloads.PrivateImage + "@" + digested
	s.vmImage = filepath.Join(folder, "next-"+runtime.GOARCH+".tar")

	err = os.WriteFile(s.vmImage, vmimagetest.Tar(t, vmimagetest.VMFiles(runtime.GOARCH)), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	s.startServer(t)
	s.startWorker(t)
	return s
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
func (s *site) worker(name string) string { return filepath.Join(s.folder, "worker", name) }

func (s *site) socket() string { return filepath.Join(s.folder, "afakt.sock") }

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
func (s *site) startServer(t *testing.T) {
	t.Helper()

	opened, err := sqlite.Open(context.Background(), filepath.Join(s.folder, "server.db"),
		afaktserver.Migrations())
	if err != nil {
		panic(err)
	}

	module, err := afaktserver.New(afaktserver.Deps{
		DB: opened.For("workloads"), DeploymentID: opened.DeploymentID, Secrets: noGrants{},
		Content: s.content, Project: "project_01kc000000e008000000000001", Version: "test",
		Log: s.log,
	})
	if err != nil {
		panic(err)
	}

	forWorkers, err := workerhttp.NewHandler(workerhttp.Deps{Workloads: module, Log: s.log})
	if err != nil {
		panic(err)
	}

	forPeople, err := workloadshttp.New(workloadshttp.Deps{Workloads: module, Log: s.log})
	if err != nil {
		panic(err)
	}

	linkMux, apiMux := http.NewServeMux(), http.NewServeMux()
	forWorkers.RegisterHTTP(linkMux)
	forPeople.RegisterHTTP(apiMux)

	running, cancel := context.WithCancel(context.Background())
	ran := make(chan error, 1)

	go func() { ran <- module.Run(running) }()

	stopLink := serve(t, s.log, linkMux, filepath.Join(s.folder, "link.sock"), workerhttp.ReportRoute)
	stopAPI := serve(t, s.log, apiMux, s.socket())

	s.stopServer = sync.OnceFunc(func() {
		cancel()

		err := <-ran
		if err != nil {
			t.Error(err)
		}

		stopLink()
		stopAPI()

		_ = opened.Close()
	})
	t.Cleanup(s.stopServer)
}

func (s *site) startWorker(t *testing.T) {
	t.Helper()

	wire, err := worker.New(sdk.Config{
		Address: "", Socket: filepath.Join(s.folder, "link.sock"),
		CheckPeer: func(*net.UnixConn) error { return nil }, Timeout: 30 * time.Second, MaxAnswer: 0,
	})
	if err != nil {
		panic(err)
	}

	var paths folders.Folders

	paths.Assets, paths.State = s.worker(""), s.worker("workloads")
	paths.Cache, paths.Logs = s.worker("cache"), s.worker("logs")
	paths.Runtime, paths.Link = s.worker("run"), filepath.Join(s.folder, "link.sock")

	host := standInHost{
		Server: local.Server{
			Folders: func(context.Context) (folders.Folders, error) { return paths, nil },
			VMImage: s.vmImage,
		},
		paths: paths, image: s.vmImage,
	}
	module := New(Deps{
		Name: "stand-in", Version: "test", Platform: programs.New().Platform(),
		Log: s.log,
		Open: func(ctx context.Context) (*app.Identity, error) {
			return workeridentity.Open(ctx, s.worker(""))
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

	s.stopWorker = sync.OnceFunc(func() {
		cancel()

		err := <-ran
		if err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(s.stopWorker)
}

// command is the built afakt-next against the site's server.
func (s *site) command(args ...string) *exec.Cmd {
	binary := os.Getenv("AFAKT_NEXT_TEST_BIN")
	// Not exec.Command, which the linter refuses for a path in a variable.
	command := new(exec.Cmd)
	command.Path = binary
	command.Args = append([]string{binary, "--socket", s.socket(), "workload"}, args...)
	command.Env = []string{"HOME=" + s.folder}

	return command
}

func (s *site) next(t *testing.T, args ...string) (int, string) {
	t.Helper()

	command := s.command(args...)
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
func (s *site) files(t *testing.T, id string) []string {
	t.Helper()

	var provider vmprovider.Provider

	provider.State = s.worker("workloads")
	name := filepath.Base(provider.Folder(id))

	var found []string

	err := filepath.WalkDir(s.worker(""), func(path string, _ fs.DirEntry, err error) error {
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

func (s *site) create(t *testing.T, command ...string) string {
	t.Helper()

	status, out := s.next(t, append([]string{"create", "--image", s.image, "--"}, command...)...)
	if status != 0 {
		t.Fatalf("create: %d %s", status, out)
	}

	return workloadID(t, out)
}

func workloadID(t *testing.T, text string) string {
	t.Helper()

	for _, word := range strings.Fields(text) {
		if strings.HasPrefix(word, "workload_") && !strings.HasPrefix(word, "workload_instance_") {
			return strings.Trim(word, `"'():,.`)
		}
	}

	t.Fatalf("no workload ID in %q", text)

	return ""
}

func (s *site) only(t *testing.T) string {
	t.Helper()

	status, out := s.next(t, "list")
	if status != 0 {
		t.Fatalf("list: %d %s", status, out)
	}

	return workloadID(t, out)
}

// ended waits until the workload's command has ended and the server knows.
func (s *site) ended(t *testing.T, id string) {
	t.Helper()

	eventually(t, "the end of "+id, func() bool {
		_, out := s.next(t, "view", id)

		return strings.Contains(out, "Exited")
	})
}

func (s *site) deleted(t *testing.T, id string) {
	t.Helper()

	eventually(t, "the files of "+id+" to go", func() bool { return len(s.files(t, id)) == 0 })
	eventually(t, "the server to terminate "+id, func() bool {
		_, out := s.next(t, "view", id)

		return strings.Contains(out, "Terminated")
	})

	_, out := s.next(t, "list")
	if strings.Contains(out, id) {
		t.Errorf("list has the deleted workload:\n%s", out)
	}
}

func (s *site) delete(t *testing.T, id string) {
	t.Helper()

	status, out := s.next(t, "delete", id)
	if status != 0 || out != id+" (Terminated)\n" {
		t.Fatalf("delete: exit %d, %q", status, out)
	}

	// The command returns only once nothing is left.
	if left := s.files(t, id); len(left) != 0 {
		t.Errorf("after delete, the worker still has %v", left)
	}
}

func TestDeleteRunningAndEnded(t *testing.T) {
	t.Parallel()

	s := newSite(t)

	running := s.create(t, "sleep")
	eventually(t, "the command to start", func() bool {
		_, out := s.next(t, "view", running)

		return strings.Contains(out, "Running")
	})

	if len(s.files(t, running)) == 0 {
		t.Fatal("a running workload has no files to delete")
	}

	s.delete(t, running)
	s.deleted(t, running)
	// A second delete succeeds and changes nothing.
	s.delete(t, running)

	ended := s.create(t, "exit")
	s.ended(t, ended)

	if len(s.files(t, ended)) == 0 {
		t.Fatal("an ended workload keeps no files")
	}

	s.delete(t, ended)
	s.deleted(t, ended)
}

func TestRunRemove(t *testing.T) {
	t.Parallel()

	s := newSite(t)

	status, out := s.next(t, "run", "--rm", "--image", s.image, "--", "exit")
	if status != 0 || out != "started\n" {
		t.Errorf("run --rm: exit %d, %q", status, out)
	}

	status, list := s.next(t, "list")
	if status != 0 || !strings.Contains(list, "No workloads.") {
		t.Errorf("run --rm left a workload: %d %s", status, list)
	}

	entries, err := os.ReadDir(s.worker("workloads"))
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

	s := newSite(t)
	release := filepath.Join(s.folder, "release")

	command := s.command("run", "--rm", "--image", s.image, "--", "wait", release)

	err := command.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = command.Process.Kill() })

	var id string

	eventually(t, "a workload with files", func() bool {
		_, out := s.next(t, "list")
		if strings.Contains(out, "No workloads.") {
			return false
		}

		id = workloadID(t, out)
		_, out = s.next(t, "view", id)

		return strings.Contains(out, "Running") && len(s.files(t, id)) > 0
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

	s.deleted(t, id)
}

// A delete that the worker doesn't hear of goes through once it's back, also
// after a restart of the server, and the workload stays deleted.
func TestDeleteWhileWorkerOff(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	id := s.create(t, "exit")
	s.ended(t, id)
	s.stopWorker()

	status, out := s.next(t, "delete", id)
	if status != 1 || !strings.Contains(out, "isn't deleted yet: the removal goes on until "+
		"the server has the output") {
		t.Fatalf("delete without a worker: exit %d, %q", status, out)
	}

	if len(s.files(t, id)) == 0 {
		t.Fatal("the files went without the worker")
	}

	s.stopServer()
	s.startServer(t)
	s.startWorker(t)
	s.deleted(t, id)

	s.stopWorker()
	s.stopServer()
	s.startServer(t)
	s.startWorker(t)
	s.delete(t, id)
	s.deleted(t, id)
}

func TestDeleteFilesLeft(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root removes a file in a folder without write permission")
	}

	s := newSite(t)
	id := s.create(t, "exit")
	s.ended(t, id)

	var provider vmprovider.Provider

	provider.State = s.worker("workloads")
	dir := provider.Folder(id)
	moved := filepath.Join(provider.State, ".deleted-"+filepath.Base(dir))
	locked := filepath.Join(dir, "locked")

	err := os.Mkdir(locked, 0o700)
	if err == nil {
		err = os.WriteFile(filepath.Join(locked, "disk"), nil, 0o600)
	}

	if err == nil {
		err = os.Chmod(locked, 0o500)
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chmod(filepath.Join(moved, "locked"), 0o700) })

	status, out := s.next(t, "delete", id)
	want := "workload stopped, but not all its files were deleted: " + moved + " is still there: "

	if status != 1 || !strings.Contains(out, want) || !strings.Contains(out, "permission denied") ||
		!strings.Contains(out, "fix that, and run 'afakt-next workload delete "+id+"'") {
		t.Fatalf("delete with a locked file: exit %d, %q", status, out)
	}

	_, out = s.next(t, "view", id)
	if !strings.Contains(out, "Terminating") {
		t.Errorf("a workload with files left isn't Terminating:\n%s", out)
	}

	// The other work of the worker goes on beside the files that are left.
	status, out = s.next(t, "run", "--rm", "--image", s.image, "--", "exit")
	if status != 0 || out != "started\n" {
		t.Errorf("run --rm beside them: exit %d, %q", status, out)
	}

	err = os.Chmod(filepath.Join(moved, "locked"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	s.delete(t, id)
	s.deleted(t, id)
}
