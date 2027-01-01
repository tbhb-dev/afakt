// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A worker's program beside a running server: its own module and its own API, with
// machines that the test controls. It joins as a person joins it.

package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	adminapi "go.tbhb.dev/afakt/internal/httpapi/admin"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/sdk/go/admin"
	people "go.tbhb.dev/afakt/sdk/go/workloads"
)

// patience is how long a test waits for what a worker does within a few reports.
const patience = 45 * time.Second

// startReachable starts a server whose pasted string leads to its worker API, also
// after it starts again. The port in that string is a relay's, which the test holds
// all along, and the server listens behind it on any free port. It and its worker's
// programs report every [quickCycle].
func startReachable(t *testing.T) *testServer {
	t.Helper()

	server := newTestServer(t)
	server.startReachable()

	return server
}

func (s *testServer) startReachable() {
	s.t.Helper()

	s.front = newPortRelay(s.t)
	s.start(
		"--secrets-key-file="+s.key,
		"--worker-api-origin=https://"+s.front.address,
		"--worker-api-address=127.0.0.1",
		"--worker-api-port=0",
		"--workload-api-origin="+supervisorOrigin,
		"--workload-api-address=127.0.0.1",
		"--workload-api-port=0",
	)
}

// portRelay is a port that stays the test's own, in front of a server that listens on
// another port at each start. Without a server, it closes each connection.
type portRelay struct {
	address string
	server  atomic.Pointer[string] // The server's own address, or empty or nil.
}

// newPortRelay listens until the test and what it started have ended.
func newPortRelay(t *testing.T) *portRelay {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return new(portRelay) // For the nil analyzer.
	}

	front := &portRelay{address: listener.Addr().String(), server: atomic.Pointer[string]{}}
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	var serving sync.WaitGroup

	serving.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			serving.Go(func() { front.forward(ctx, conn) })
		}
	})
	t.Cleanup(func() {
		cancel()

		_ = listener.Close()

		serving.Wait()
	})

	return front
}

// lead sends the connections from now on to the server at this address, or with an
// empty one nowhere. Those that are open stay as they are.
func (r *portRelay) lead(server string) { r.server.Store(&server) }

// forward carries the bytes of one connection both ways, until one side closes it.
func (r *portRelay) forward(ctx context.Context, worker net.Conn) {
	defer func() { _ = worker.Close() }()

	address := r.server.Load()
	if address == nil || *address == "" {
		return
	}

	server, err := new(net.Dialer).DialContext(ctx, "tcp", *address)
	if err != nil || server == nil {
		return
	}

	closeBoth := func() { _, _ = worker.Close(), server.Close() }
	defer context.AfterFunc(ctx, closeBoth)()

	var back sync.WaitGroup

	back.Go(func() {
		_, _ = io.Copy(worker, server)

		closeBoth()
	})

	_, _ = io.Copy(server, worker)

	closeBoth()
	back.Wait()
}

// restart stops the server, and starts it again with the same settings.
func (s *testServer) restart() {
	s.t.Helper()
	s.stop()
	s.start(s.args...)
}

func (s *testServer) apiSocket() string { return filepath.Join(s.dir, apiSocketFile) }

// eventually waits until done says so.
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()

	for deadline := time.Now().Add(patience); !done(); {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// workerProgram is a worker's program. Its folder and its machines last over a restart.
type workerProgram struct {
	t        *testing.T
	server   *testServer
	dir      string
	machines *workloadstest.Machines
	clock    *testClock
	log      *serverLog

	worker       *workloadstest.Worker
	stopAdmin    func()
	noHypervisor bool // Without a ready hypervisor.
}

// workerProgram starts a worker's program that has joined no server.
func (s *testServer) workerProgram() *workerProgram {
	s.t.Helper()

	return s.program(false)
}

// noHypervisorProgram starts one without a ready hypervisor.
func (s *testServer) noHypervisorProgram() *workerProgram {
	s.t.Helper()

	return s.program(true)
}

func (s *testServer) program(noHypervisor bool) *workerProgram {
	s.t.Helper()

	started := &workerProgram{
		t: s.t, server: s, dir: workloadstest.Folder(s.t),
		machines: workloadstest.NewMachines(), clock: new(testClock), log: new(serverLog),
		worker: nil, stopAdmin: nil, noHypervisor: noHypervisor,
	}
	started.start()

	return started
}

// start runs the program's module, and opens its own API as afakt-worker does.
func (p *workerProgram) start() {
	p.t.Helper()

	log := slog.New(slog.NewJSONHandler(p.log, &slog.HandlerOptions{
		AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil,
	}))
	p.worker = workloadstest.Start(p.t, workloadstest.Settings{
		Dir: p.dir, Version: testVersion, Machines: p.machines, Now: p.clock.Now, Log: log,
		NoHypervisor: p.noHypervisor, ReportInterval: p.server.cycle,
	})

	handler, err := adminapi.NewHandler(adminapi.Deps{Log: log, Worker: p.worker})
	if err != nil || handler == nil {
		p.t.Fatal(err)

		return
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	server := httpserver.New(log, mux, httpserver.Options{Socket: p.socket(), Runtime: p.dir})

	err = server.Start(p.t.Context())
	if err != nil {
		p.t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(p.t.Context()))
	done := make(chan error, 1)

	go func() { done <- server.Run(ctx) }()

	stopped := false
	p.stopAdmin = func() {
		if stopped {
			return
		}

		stopped = true

		cancel()

		err := <-done
		if err != nil {
			p.t.Error(err)
		}
	}
	p.t.Cleanup(p.stopAdmin)
}

func (p *workerProgram) stop() {
	p.stopAdmin()
	p.worker.Stop()
}

func (p *workerProgram) socket() string { return filepath.Join(p.dir, workloads.WorkerSocket) }

// join joins the server as a person does, and returns the worker's ID.
func (p *workerProgram) join() string {
	p.t.Helper()

	return workloadstest.Join(p.t, p.server.apiSocket(), p.socket(), "studio")
}

// joinedServer is the server that the worker's own API names, or nil.
func (p *workerProgram) joinedServer() *admin.WorkerServer {
	p.t.Helper()

	answer, err := workloadstest.Own(p.t, p.socket()).GetWorkerServerWithResponse(p.t.Context())
	if err != nil || answer == nil || answer.JSON200 == nil {
		p.t.Fatal("the worker's server: ", err)

		return nil
	}

	return answer.JSON200.Server
}

func (p *workerProgram) ready() {
	p.t.Helper()
	eventually(p.t, "the server takes a report of the worker", p.worker.Ready)
}

// running waits until the worker runs the virtual machine of an instance.
func (p *workerProgram) running(instance string) {
	p.t.Helper()
	eventually(p.t, "the machine of "+instance+" runs", func() bool {
		return slices.Contains(p.machines.Running(), instance)
	})
}

// workloadsClient is the client of the API of workloads, on the server's socket.
func (s *testServer) workloadsClient() *people.ClientWithResponses {
	s.t.Helper()

	transport := workloadstest.OwnUser(s.t, s.apiSocket())

	client, err := people.NewClientWithResponses(transport.URL(), people.WithHTTPClient(transport))
	if err != nil || client == nil {
		s.t.Fatal(err)

		return new(people.ClientWithResponses) // For the nil analyzer.
	}

	return client
}

// createWorkload creates a workload that needs nothing but a worker.
func (s *testServer) createWorkload() people.Workload {
	s.t.Helper()

	return createPlainWorkload(s.t, s.apiSocket())
}

// instance is the first instance of a workload as a person sees it.
func (s *testServer) instance(workload people.Workload) people.WorkloadInstance {
	s.t.Helper()

	got, err := s.workloadsClient().GetWorkloadInstanceWithResponse(
		s.t.Context(), workload.Id, workload.FirstInstanceID,
	)
	if err != nil || got == nil || got.JSON200 == nil {
		s.t.Fatal("view the instance: ", err)

		var none people.WorkloadInstance

		return none
	}

	s.answers = append(s.answers, string(got.Body))

	return *got.JSON200
}

// output is what the server has of an instance's standard output.
func (s *testServer) output(workload people.Workload) string {
	s.t.Helper()

	got, err := s.workloadsClient().ReadWorkloadOutputWithResponse(s.t.Context(), workload.Id,
		workload.FirstInstanceID, people.ReadWorkloadOutputParamsStreamStdout,
		&people.ReadWorkloadOutputParams{Offset: "0", Size: "1048576"})
	if err != nil || got == nil {
		s.t.Fatal("read the output: ", err)

		return ""
	}

	return string(got.Body)
}

// succeeded waits until the server has the instance ended with exit code 0.
func (s *testServer) succeeded(workload people.Workload) {
	s.t.Helper()
	eventually(s.t, "the instance "+workload.FirstInstanceID+" succeeds", func() bool {
		got := s.instance(workload)
		if got.Outcome != nil && *got.Outcome != people.WorkloadInstanceOutcomeSucceeded {
			s.t.Fatalf("the instance ended as %s", *got.Outcome)
		}

		return got.State == people.WorkloadInstanceStateEnded
	})
}

// forceRemove removes a worker with what the server has on it.
func (s *testServer) forceRemove(workerID string) {
	s.t.Helper()

	seen := s.admin(http.MethodGet, workersPath+"/"+workerID)

	got := s.admin(http.MethodDelete, workersPath+"/"+workerID+"?force=true",
		"If-Match", seen.header.Get("ETag"))
	if got.status != http.StatusOK && got.status != http.StatusNoContent {
		s.t.Fatalf("remove %s: %s %s", workerID, got, got.body)
	}
}
