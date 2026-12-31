// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Never: a removed worker that goes on, work that gets lost over a renewal, a
// restart that ends workloads, a worker without a server that breaks, and a secret in
// a record.

package main

import (
	"encoding/base64"
	"encoding/hex"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/sdk/go/admin"
	people "go.tbhb.dev/afakt/sdk/go/workloads"
)

// Never: a removed worker that goes on.
func TestWorkerAPIRemovedProgramStops(t *testing.T) {
	t.Parallel()

	server := startReachable(t)
	worker := server.workerProgram()
	first := worker.join()
	worker.ready()

	workload := server.createWorkload()
	worker.running(workload.FirstInstanceID)

	server.forceRemove(first)
	checkRemoval(t, worker, workload)

	// No request follows, over more than the pause between two reports.
	asked := server.requests()

	time.Sleep(12 * time.Second)

	if now := server.requests(); len(now) != len(asked) {
		t.Errorf("the removed worker still asks: %q", now[len(asked):])
	}

	if !strings.Contains(worker.log.String(), "somebody removed this worker on the server") {
		t.Error("the log doesn't say what happened")
	}

	// It joins again with a new token, and the same lasting key, as a new worker.
	second := worker.join()
	if second == first {
		t.Error("a removed worker came back with its ID")
	}

	worker.ready()

	// The same after a removal while the worker was away.
	next := server.createWorkload()
	worker.running(next.FirstInstanceID)
	worker.stop()
	server.forceRemove(second)
	worker.start()
	checkRemoval(t, worker, next)
}

// checkRemoval wants the machine gone, its disk kept, and no server.
func checkRemoval(t *testing.T, worker *workerProgram, workload people.Workload) {
	t.Helper()

	instance := workload.FirstInstanceID

	eventually(t, "the machines of a removed worker end", func() bool {
		return len(worker.machines.Running()) == 0
	})
	eventually(t, "a removed worker forgets its server", func() bool {
		return worker.joinedServer() == nil
	})

	if !slices.Contains(worker.machines.Disks(), instance) {
		t.Errorf("the disk of %s is gone: %v", instance, worker.machines.Disks())
	}

	_, err := os.Stat(filepath.Join(worker.dir, "lasting.key"))
	if err != nil {
		t.Errorf("the lasting key: %v", err)
	}
}

// Never: work that gets lost over a renewal.
func TestWorkerAPINothingLostOverRenewal(t *testing.T) {
	t.Parallel()

	server := startReachable(t)
	worker := server.workerProgram()
	worker.join()
	worker.ready()

	workload := server.createWorkload()
	worker.running(workload.FirstInstanceID)

	before := server.count("audit", "SELECT count(*) FROM audit_events")
	renewals := server.renewalsAsked()

	var written strings.Builder

	// Each step is past the next renewal of the certificate, while a report is open
	// and output is on its way.
	for step := range 6 {
		worker.clock.set(30*time.Minute + time.Duration(step)*2*time.Minute)

		line := "line " + strconv.Itoa(step) + "\n"
		written.WriteString(line)
		worker.machines.Write(workload.FirstInstanceID, line)

		eventually(t, "the server has "+line, func() bool {
			return server.output(workload) == written.String()
		})
		time.Sleep(time.Second)
	}

	if got := server.renewalsAsked() - renewals; got < 3 {
		t.Errorf("%d renewals, after %d records", got, before)
	}

	// A reservation that comes during the renewals isn't missed.
	next := server.createWorkload()

	worker.clock.set(45 * time.Minute)
	worker.machines.Exit(workload.FirstInstanceID, 0)
	server.succeeded(workload)

	if got := server.output(workload); got != written.String() {
		t.Errorf("the output is %q, want %q", got, written.String())
	}

	worker.running(next.FirstInstanceID)
	worker.machines.Exit(next.FirstInstanceID, 0)
	server.succeeded(next)
}

// Never: a restart that ends workloads.
func TestWorkerAPIRestartsKeepWorkloads(t *testing.T) {
	t.Parallel()

	server := startReachable(t)
	worker := server.workerProgram()
	workerID := worker.join()
	worker.ready()

	workload := server.createWorkload()
	worker.running(workload.FirstInstanceID)

	var written strings.Builder

	for name, restart := range map[string]func(){
		"the worker": func() {
			worker.stop()
			worker.start()
		},
		"the server": server.restart,
		"both": func() {
			worker.stop()
			server.stop()
			// The worker waits for the server.
			worker.start()
			time.Sleep(time.Second)
			server.start(server.args...)
		},
	} {
		restart()

		line := name + "\n"
		written.WriteString(line)
		worker.machines.Write(workload.FirstInstanceID, line)

		eventually(t, "after a restart of "+name+", the server has the output", func() bool {
			return server.output(workload) == written.String()
		})

		if got := server.instance(workload); got.State != people.WorkloadInstanceStateClaimed {
			t.Errorf("after a restart of %s, the instance is %s", name, got.State)
		}

		if !slices.Contains(worker.machines.Running(), workload.FirstInstanceID) {
			t.Errorf("a restart of %s ended the machine", name)
		}
	}

	if got := worker.joinedServer(); got == nil || got.WorkerID == nil ||
		*got.WorkerID != workerID {
		t.Errorf("after the restarts, the server is %+v", got)
	}

	checkLeaveKeepsMachine(t, worker, workload, workerID)
	worker.ready()
	worker.machines.Exit(workload.FirstInstanceID, 0)
	server.succeeded(workload)
}

// checkLeaveKeepsMachine has a worker leave and join again. After a leave, the
// machine runs on. The same worker reports it after a join.
func checkLeaveKeepsMachine(
	t *testing.T, worker *workerProgram, workload people.Workload, workerID string,
) {
	t.Helper()

	worker.leave()
	time.Sleep(time.Second)

	if !slices.Contains(worker.machines.Running(), workload.FirstInstanceID) {
		t.Error("a leave ended the machine")
	}

	if again := worker.join(); again != workerID {
		t.Errorf("after a leave, the same key joined as %s, not %s", again, workerID)
	}
}

// Never: a worker without a server that breaks.
func TestWorkerAPIWithoutAServer(t *testing.T) {
	t.Parallel()

	server := startReachable(t)
	worker := server.workerProgram()

	for range 2 {
		if got := worker.joinedServer(); got != nil || worker.worker.Ready() {
			t.Fatalf("a new worker has the server %+v", got)
		}

		worker.stop()
		worker.start()
	}

	// A leave without a server has nothing to do.
	worker.leave()

	var first string

	for round := range 10 {
		workerID := worker.join()
		if round == 0 {
			first = workerID
		}

		if workerID != first {
			t.Fatalf("join %d gave %s, not %s", round, workerID, first)
		}

		worker.leave()

		if got := worker.joinedServer(); got != nil {
			t.Fatalf("after leave %d, the server is %+v", round, got)
		}
	}

	// The one program still joins, reports and takes work.
	worker.join()
	worker.ready()

	workload := server.createWorkload()
	worker.running(workload.FirstInstanceID)
	worker.machines.Exit(workload.FirstInstanceID, 0)
	server.succeeded(workload)
}

// Never: a secret in a record.
func TestWorkerAPINoSecretOfAProgramInARecord(t *testing.T) {
	t.Parallel()

	server := startReachable(t)
	worker := server.workerProgram()

	// The join as a person does it, with the string kept for the search.
	join := func() {
		pasted := workloadstest.Token(t, server.apiSocket())
		server.secrets = append(server.secrets, pasted, strings.TrimPrefix(pasted, "afakt_wt_"))

		answer, err := workloadstest.Own(t, worker.socket()).JoinServerWithResponse(t.Context(),
			admin.JoinRequest{JoinString: pasted, Name: "studio"})
		if err != nil || answer == nil || answer.JSON200 == nil {
			t.Fatal("join: ", err)

			return
		}

		server.answers = append(server.answers, string(answer.Body))
	}

	join()
	worker.ready()

	workload := server.createWorkload()
	worker.running(workload.FirstInstanceID)
	// A renewal, a leave, a join with a used key, and a removal.
	renewals := server.renewalsAsked()

	worker.clock.set(30 * time.Minute)
	// A request has the certificate renewed. Without one, the session looks at the
	// clock only once a minute, and a report that waits for news sends nothing.
	worker.machines.Write(workload.FirstInstanceID, "a line\n")
	eventually(t, "a renewal", func() bool { return server.renewalsAsked() > renewals })
	worker.clock.set(0)
	worker.leave()
	join()
	worker.ready()

	got := server.admin(http.MethodGet, workersPath)
	server.answers = append(server.answers, string(got.body))

	joined := worker.joinedServer()
	if joined == nil || joined.WorkerID == nil {
		t.Fatal("the worker has no server")

		return
	}

	server.forceRemove(*joined.WorkerID)
	eventually(t, "the removal", func() bool { return worker.joinedServer() == nil })

	key, err := os.ReadFile(filepath.Join(worker.dir, "lasting.key"))
	if err != nil {
		t.Fatal(err)
	}

	server.secrets = append(server.secrets,
		base64.StdEncoding.EncodeToString(key)[:64], hex.EncodeToString(key)[:64])
	server.secrets = append(server.secrets, worker.bootTokens()...)
	searchSecrets(t, server, worker.log.String(), kept(t, worker.dir))
}

// bootTokens are the ones that boots got for their supervisors, which no record has.
func (p *workerProgram) bootTokens() []string {
	p.t.Helper()

	tokens := p.machines.Tokens()
	if len(tokens) == 0 {
		p.t.Fatal("no boot asked for a token")
	}

	return tokens
}

// kept is each record that the worker's folder has, apart from its lasting key.
func kept(t *testing.T, dir string) string {
	t.Helper()

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = root.Close() }()

	var all strings.Builder

	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || path == "lasting.key" {
			return err
		}

		data, err := root.ReadFile(path)
		all.Write(data)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return all.String()
}

// searchSecrets looks for each proof that went over the wire, and for what any
// token, certificate request or key looks like, in all that both programs wrote.
func searchSecrets(t *testing.T, server *testServer, workerLog, workerFolder string) {
	t.Helper()

	proofs := server.proofs()
	if len(proofs) < 5 {
		t.Fatalf("only %d proofs went over the wire", len(proofs))
	}

	checkNoSecrets(t, server)

	for place, text := range map[string]string{
		"the worker's log": workerLog, "the server's log": server.log.String(),
		"an answer": strings.Join(server.answers, "\n"), "the worker's folder": workerFolder,
	} {
		for _, shape := range []string{
			"afakt_wt_", "eyJ", "CERTIFICATE REQUEST", "PRIVATE KEY",
		} {
			if strings.Contains(text, shape) {
				t.Errorf("%s has what starts with %q", place, shape)
			}
		}

		for _, secret := range slices.Concat(proofs, server.secrets) {
			if strings.Contains(text, secret) {
				t.Errorf("%s has a secret of %d bytes", place, len(secret))
			}
		}
	}
}

// Never: work that nobody takes. A worker without link.sock refuses an instance with a
// model account, the reason shows to a person, and a worker with link.sock takes it.
func TestWorkerAPIModelAccountNeedsALink(t *testing.T) {
	t.Parallel()

	server := startReachable(t)
	without := server.workerProgram()
	without.join()
	without.ready()

	workload := server.create("claude-code:primary")

	eventually(t, "the worker refuses the instance", func() bool {
		return server.instance(workload).Refusal != nil
	})

	// This is what "afakt workload view" shows.
	seen := server.instance(workload)
	if seen.State != people.WorkloadInstanceStateWaiting || seen.Refusal.WorkerName != "studio" ||
		seen.Refusal.Reason != "NoModelLink" || seen.Refusal.Message == nil ||
		!strings.Contains(*seen.Refusal.Message, "--link-socket") {
		t.Fatalf("the refusal: %+v %+v", seen.State, seen.Refusal)
	}

	if disks := without.machines.Disks(); len(disks) != 0 {
		t.Errorf("the worker made a folder for %v", disks)
	}

	// Cordoned, the first worker takes nothing more, so the next try is the other's.
	joined := without.joinedServer()
	if joined == nil || joined.WorkerID == nil {
		t.Fatal("the worker has no server")

		return
	}

	server.cordon(*joined.WorkerID)

	with := server.linkedWorkerProgram("desk")
	// The next try is a minute away, so the test moves it to now.
	server.execute("workloads", "UPDATE workload_instances SET retry_after=NULL WHERE id='"+
		workload.FirstInstanceID+"'")
	with.running(workload.FirstInstanceID)
}
