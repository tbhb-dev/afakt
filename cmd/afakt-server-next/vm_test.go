// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

// The whole way of a workload's tokens in a real virtual machine: this server, the
// built worker, supervisor and proxy, and a stand-in for the provider. It needs
// Linux with /dev/kvm, bubblewrap and the network, so it runs on request alone:
//
//	bazel test //cmd/afakt-server-next:afakt-server-next_test \
//	    --test_env=AFAKT_TEST_VM=1 --test_filter=TestVM

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	people "go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// The image has a TLS client, and runs as root.
	vmImage = "docker.io/library/python@sha256:" +
		"2dafa4c95926379dcc636436837cce19e084c7c42cf65f141e011529febca06e"
	// vmLimit covers the first fetch of the VM image and of the container image.
	vmLimit = 8 * time.Minute
	// vmWorker is the built worker, with the programs that it runs beside it.
	vmWorker = "./cmd/afakt-server-next/vm/afakt-worker-next"
)

// vmHarness asks for a model every second, as a harness that trusts the certificate
// of its proxy, until an answer says that the server has started again.
const vmHarness = `
import os, ssl, time, urllib.request
trust = ssl.create_default_context(cafile=os.environ["NODE_EXTRA_CA_CERTS"])
key = os.environ["CLAUDE_CODE_OAUTH_TOKEN"]
print("sign-in", key)
answer = ""
while "after" not in answer:
    request = urllib.request.Request(os.environ["ANTHROPIC_BASE_URL"] + "/v1/messages",
        data=b"{}", headers={"Authorization": "Bearer " + key})
    try:
        with urllib.request.urlopen(request, context=trust, timeout=20) as response:
            answer = " ".join(line.decode().strip() for line in response if line.strip())
            print("answer", answer)
    except Exception as error:
        print("no answer", error)
    time.sleep(1)
`

// Never: parts that only work apart. A workload runs its command in a real virtual
// machine, gets a streamed answer of a model through its placeholder, and gets the
// next one after the server has started again.
func TestVMWorkloadRunsWithTokens(t *testing.T) {
	t.Parallel()

	if os.Getenv("AFAKT_TEST_VM") == "" {
		t.Skip("needs a real virtual machine: set AFAKT_TEST_VM")
	}

	server, provider := startVMServer(t)
	startVMWorker(t, server)

	plain := server.createInVM("", "echo", "hello from the machine")
	server.awaitVM("the command's output", plain, func() bool {
		return strings.Contains(server.output(plain), "hello from the machine")
	})
	server.awaitVM("the command's end", plain, func() bool {
		return server.instance(plain).State == people.WorkloadInstanceStateEnded
	})

	harness := server.createInVM(primary, "python3", "-u", "-c", vmHarness)
	server.awaitVM("a streamed answer", harness, func() bool {
		return strings.Contains(server.output(harness), "answer data: before data: whole")
	})

	server.restart()
	provider.restarted.Store(true)

	server.awaitVM("an answer after the restart", harness, func() bool {
		return strings.Contains(server.output(harness), "answer data: after data: whole")
	})

	got := server.output(harness)
	if !strings.Contains(got, "sign-in placeholder") || strings.Contains(got, signInOne) {
		t.Errorf("the workload saw:\n%s", got)
	}

	if provider.signIn.Load() != "Bearer "+signInOne {
		t.Errorf("the provider got %q", provider.signIn.Load())
	}
}

// vmProvider is what the stand-in for the provider saw, and what it says.
type vmProvider struct {
	restarted atomic.Bool
	signIn    atomic.Value
}

func (p *vmProvider) answer(writer http.ResponseWriter, request *http.Request) {
	p.signIn.Store(request.Header.Get("Authorization"))

	said := "before"
	if p.restarted.Load() {
		said = "after"
	}

	// Two pieces with a pause between them, so that the answer is a stream.
	_, _ = io.WriteString(writer, "data: "+said+"\n\n")
	_ = http.NewResponseController(writer).Flush()

	time.Sleep(200 * time.Millisecond)

	_, _ = io.WriteString(writer, "data: whole\n\n")
}

// startVMServer starts a server with both APIs at ports that stay over a restart, a
// model account, and the stand-in for its provider.
func startVMServer(t *testing.T) (*testServer, *vmProvider) {
	t.Helper()

	server, standIn, _ := newModelServer(t)
	provider := new(vmProvider)
	answer := http.HandlerFunc(provider.answer)
	standIn.instead.Store(&answer)

	// A worker takes work only from a server of its own version of afakt.
	version, err := exec.CommandContext(t.Context(), vmWorker, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}

	server.version = strings.TrimSpace(string(version))

	workerPort, supervisorPort := freePort(t), freePort(t)
	server.start(
		"--secrets-key-file="+server.key,
		"--worker-api-origin=https://127.0.0.1:"+workerPort,
		"--worker-api-address=127.0.0.1", "--worker-api-port="+workerPort,
		"--workload-api-origin=https://127.0.0.1:"+supervisorPort,
		"--workload-api-address=127.0.0.1", "--workload-api-port="+supervisorPort,
	)
	server.profile("primary", signInOne)

	return server, provider
}

// startVMWorker runs the built worker and joins it with a token string. Its lasting
// key is a file in its folder.
func startVMWorker(t *testing.T, server *testServer) {
	t.Helper()

	dir := workloadstest.Folder(t)
	log := new(serverLog)

	worker := exec.CommandContext(t.Context(), vmWorker)
	worker.Env = []string{
		"AFAKT_NEXT_STORAGE_ASSETS=" + dir, "AFAKT_NEXT_WORKER_KEY_IN_FILE=true",
		"HOME=" + t.TempDir(), "PATH=/usr/bin:/bin",
	}
	worker.Stderr = log
	worker.Cancel = func() error { return worker.Process.Signal(syscall.SIGTERM) }
	worker.WaitDelay = time.Minute

	err := worker.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = worker.Wait() // The end of the test's context stops it.

		if t.Failed() {
			t.Logf("the worker's log:\n%s", log)
		}
	})

	socket := filepath.Join(dir, "worker.sock")

	eventually(t, "the worker opens its socket", func() bool {
		_, err := os.Stat(socket)

		return err == nil
	})
	workloadstest.Join(t, server.apiSocket(), socket, "studio")
}

// createInVM creates a workload that runs command, with a model account if profile
// isn't empty.
func (s *testServer) createInVM(profile string, command ...string) people.Workload {
	s.t.Helper()

	var spec people.WorkloadSpec

	spec.Type = people.WorkloadSpecTypeJob
	spec.Resources = people.WorkloadResources{Vcpus: 2, Memory: "1GiB"}
	spec.Containers = []people.WorkloadContainer{{
		Name: mainContainer, Image: vmImage, Command: command, StdinContent: nil,
	}}

	if profile != "" {
		spec.LlmProfile = &profile
	}

	created, err := s.workloadsClient().CreateWorkloadWithResponse(s.t.Context(), spec)
	if err != nil || created == nil || created.JSON201 == nil {
		s.t.Fatal("create the workload: ", err)

		var none people.Workload

		return none // For the nil analyzer.
	}

	return *created.JSON201
}

// awaitVM waits until done says so about a workload, as long as a machine may take.
func (s *testServer) awaitVM(what string, workload people.Workload, done func() bool) {
	s.t.Helper()

	for deadline := time.Now().Add(vmLimit); !done(); {
		if time.Now().After(deadline) {
			seen := s.instance(workload)
			s.t.Fatalf("never %s: %s, %+v\n%s", what, seen.State, seen.Refusal, s.output(workload))
		}

		time.Sleep(time.Second)
	}
}
