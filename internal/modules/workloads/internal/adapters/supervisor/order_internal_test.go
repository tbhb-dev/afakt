// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

const (
	// handed is the fake proxy that says that it has its handover, and then waits for its end.
	handed = "handed"
	// handedFile is where it says so, beside its program.
	handedFile = "handed"
)

var errNoPower = errors.New("the test's machine doesn't boot")

// sayHanded writes the workload's ID that the handover has, and waits.
func sayHanded(document handover.Document) error {
	beside, err := os.OpenRoot(filepath.Dir(os.Args[0]))
	if err != nil {
		return err
	}

	defer func() { _ = beside.Close() }()

	err = beside.WriteFile(handedFile+".part", []byte(document.WorkloadID), 0o600)
	if err != nil {
		return err
	}

	err = beside.Rename(handedFile+".part", handedFile)
	if err != nil {
		return err
	}

	time.Sleep(testLimit)

	return nil
}

// Safety: the workload proxy runs and has its handover before the machine boots. A proxy of a boot that fails there
// ends with it.
func TestProxyHasItsHandoverBeforeTheMachineBoots(t *testing.T) {
	t.Parallel()

	ctx, fixture := newBrokenWorld(t, handed)
	instance := fixture.instance(ctx, http.StatusOK)
	beside := os.DirFS(filepath.Dir(fixture.supervisor.Proxy))

	var workload []byte

	instance.PowerOn = func() (net.Listener, error) {
		for until := time.Now().Add(testLimit / 2); time.Now().Before(until); time.Sleep(time.Millisecond) {
			said, err := fs.ReadFile(beside, handedFile)
			if err == nil {
				workload = said

				break
			}
		}

		return nil, errNoPower
	}

	began := time.Now()

	_, err := fixture.supervisor.Supervise(ctx, instance)
	if !errors.Is(err, errNoPower) {
		t.Fatal(err)
	}

	if string(workload) != instance.ID {
		t.Errorf("at the machine's boot, the proxy had the handover of %q", workload)
	}

	if time.Since(began) >= testLimit {
		t.Error("the proxy of a boot that failed didn't end")
	}
}

// Safety: the proxy's sandbox is named after the instance, so that another instance of the workload gets another one.
// Model requests keep the workload's ID.
func TestTheInstanceNamesTheProxysSandbox(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)

	var sandbox, workload string

	fixture.supervisor.startWith = func(
		ctx context.Context, path string, log io.Writer, instance string, document handover.Document,
	) (*proxyProcess, *proxyproc.Guests, net.Conn, error) {
		sandbox, workload = instance, document.WorkloadID

		return startProxy(ctx, path, log, instance, document)
	}

	instance := fixture.instance(ctx, http.StatusOK)
	instance.PowerOn = func() (net.Listener, error) { return nil, errNoPower }

	_, err := fixture.supervisor.Supervise(ctx, instance)
	if !errors.Is(err, errNoPower) {
		t.Fatal(err)
	}

	if sandbox != instance.Claim.InstanceID || workload != instance.ID || sandbox == workload {
		t.Errorf("the sandbox %q for the workload %q", sandbox, workload)
	}
}
