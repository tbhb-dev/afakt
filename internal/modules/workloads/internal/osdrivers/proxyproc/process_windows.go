// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyinherit"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/jobobject/host"
)

// DisableCoreDumps tells Windows Error Reporting to leave this process's heap out of a report. The proxy does the
// same for itself, with [proxyinherit.DisableCoreDumps], before it reads its handover.
func DisableCoreDumps() error { return proxyinherit.DisableCoreDumps() }

// KillWithParent keeps the proxy from opening a console window: the supervisor has none for it to share. What ends
// the proxy with the supervisor is the job of [LimitMemory].
func KillWithParent(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = new(syscall.SysProcAttr)
	}

	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}

// SocketPair is unavailable on Windows.
func SocketPair() (net.Conn, *os.File, error) { return nil, nil, errors.ErrUnsupported }

// SocketFile is unavailable on Windows.
func SocketFile(net.Conn) (*os.File, error) { return nil, errors.ErrUnsupported }

// Limit is the job object of a started proxy.
type Limit struct {
	job    *host.Limited
	closed chan struct{}
}

// LimitMemory puts the started proxy into a job of its own, which ends the proxy when this process ends, however it
// ends. A proxy that asks for more than [MemoryLimit] is refused and may hang, so it's ended at once. Call this
// before the proxy gets any secret. A supervisor that ends before this call ends the proxy too: the proxy then gets
// no handover.
func LimitMemory(proxy *os.Process) (*Limit, error) {
	job, err := host.NewLimited(host.Limits{Memory: MemoryLimit, Processes: 1})
	if err != nil {
		return nil, err
	}

	err = job.Add(proxy)
	if err != nil {
		return nil, errors.Join(err, job.Close())
	}

	limit := &Limit{job: job, closed: make(chan struct{})}

	go func() {
		select {
		case <-job.Exceeded():
			_ = proxy.Kill() // It fails only if the proxy has ended already.
		case <-limit.closed:
		}
	}()

	return limit, nil
}

// Close gives the job back, which ends the proxy if it still runs, and reports whether the proxy went over its limit.
// Call it once, after the proxy has ended.
func (l *Limit) Close() (bool, error) {
	err := l.job.Close()
	close(l.closed)

	select {
	case <-l.job.Exceeded():
		return true, err
	default:
		return false, err
	}
}
