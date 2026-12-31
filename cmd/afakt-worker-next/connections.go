// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/privatefolder"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	workerLockFile     = "worker.lock"
	telemetryStopLimit = 5 * time.Second
	linkDialTimeout    = 5 * time.Second
	backoffMultiplier  = 2

	defaultProbeInitialBackoff = 100 * time.Millisecond
	defaultProbeMaxBackoff     = 5 * time.Second
	defaultProbeInterval       = 500 * time.Millisecond
)

var (
	errSharedWorkerFolder = errors.New(
		"a second worker needs its own --data-dir or AFAKT_NEXT_STORAGE_ASSETS",
	)
	errRelativeLinkPath = errors.New("server link socket path must be absolute")
	errLinkNotSocket    = errors.New("server link path is a symlink or not a Unix socket")
	errLinkOtherUser    = errors.New("server link socket belongs to another user")
	errLinkPeerOther    = errors.New("server on link socket does not run as this user")
)

type probeTiming struct {
	initialBackoff time.Duration
	maxBackoff     time.Duration
	interval       time.Duration
}

func defaultProbeTiming() probeTiming {
	return probeTiming{
		initialBackoff: defaultProbeInitialBackoff,
		maxBackoff:     defaultProbeMaxBackoff,
		interval:       defaultProbeInterval,
	}
}

type workerLock struct {
	lock     *files.Lock
	path     string
	released atomic.Bool
}

// Held only reports a local release because the OS holds the file lock until unlock or exit.
func (l *workerLock) Held(context.Context) error {
	if l.released.Load() {
		return ownership.ErrServerLockLost
	}

	return nil
}

// Release frees the lock. Releasing twice succeeds.
func (l *workerLock) Release() error {
	if l.released.Swap(true) {
		return nil
	}

	err := l.lock.Unlock()
	if err != nil {
		return fmt.Errorf("release worker folder lock: %w", err)
	}

	return nil
}

func acquireWorkerFolder(
	ctx context.Context, dataDir string, log *slog.Logger,
) (*workerLock, string, error) {
	err := privatefolder.Prepare(ctx, log, dataDir, "worker")
	if err != nil {
		return nil, "", fmt.Errorf("prepare worker data folder: %w", err)
	}

	realDir, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return nil, "", fmt.Errorf("resolve worker data folder: %w", err)
	}

	lockPath := filepath.Join(realDir, workerLockFile)

	err = atomicfile.Create(lockPath)
	if err != nil {
		return nil, "", fmt.Errorf("create worker lock file: %w", err)
	}

	lock, err := files.TryLock(lockPath, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return nil, "", fmt.Errorf(
			"another afakt worker uses the folder %s: %w", realDir, errSharedWorkerFolder,
		)
	}

	if err != nil {
		return nil, "", fmt.Errorf("lock worker data folder: %w", err)
	}

	return &workerLock{lock: lock, path: lockPath, released: atomic.Bool{}}, lockPath, nil
}

// linkConn owns the single HTTP client shared by every worker module and tracks
// whether the server's link.sock is currently reachable.
//
// cmd/afakt-server-next serves unencrypted HTTP/2 beside HTTP/1.1 on link.sock,
// and no health route there. The worker's requests need only HTTP/1.1, so this
// client treats a verified Unix socket connection (same owner and peer user) as
// reachable.
type linkConn struct {
	socket    string
	uid       int
	timing    probeTiming
	reachable atomic.Bool
}

func newLinkConn(socket string, timing probeTiming) *linkConn {
	return &linkConn{socket: socket, uid: os.Geteuid(), timing: timing, reachable: atomic.Bool{}}
}

// config says how a client reaches the server: over link.sock, and only while the
// socket file and the process that answers both belong to this user.
func (l *linkConn) config() sdk.Config {
	return sdk.Config{
		Address: "", Socket: l.socket, CheckPeer: l.check, Timeout: 0, MaxAnswer: 0,
	}
}

// check runs on each new connection, before a byte goes over it.
func (l *linkConn) check(conn *net.UnixConn) error {
	err := l.checkSocket()
	if err != nil {
		return err
	}

	err = sockets.CheckPeer(conn, l.uid, sockets.Peer)
	if err != nil {
		return fmt.Errorf("%w: %q: %w", errLinkPeerOther, l.socket, err)
	}

	return nil
}

// checkSocket refuses a link path that isn't a socket of this user.
func (l *linkConn) checkSocket() error {
	if !filepath.IsAbs(l.socket) {
		return fmt.Errorf("%w: %q", errRelativeLinkPath, l.socket)
	}

	owner, err := files.SocketOwner(l.socket)

	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return fmt.Errorf("check server link socket: %w", err)
	case errors.Is(err, os.ErrInvalid):
		return fmt.Errorf("%w: %q", errLinkNotSocket, l.socket)
	case err != nil:
		return fmt.Errorf("server link socket unavailable: %w", err)
	case owner != l.uid:
		return fmt.Errorf("%w: %q", errLinkOtherUser, l.socket)
	}

	return nil
}

func (l *linkConn) ready(context.Context) bool {
	return l.reachable.Load()
}

// probe asks the server for its root. It has no route there, so whatever comes back
// over an opened connection says that the server is there.
func (l *linkConn) probe(ctx context.Context) error {
	err := l.checkSocket()
	if err != nil {
		return err
	}

	client, err := sdk.New(l.config())
	if err != nil {
		return fmt.Errorf("set up the server link: %w", err)
	}

	probeCtx, cancel := context.WithTimeout(ctx, linkDialTimeout)
	defer cancel()

	url := client.URL() + "/"

	request, err := http.NewRequestWithContext(probeCtx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return fmt.Errorf("probe the server link: %w", err)
	}

	answer, err := client.Do(request)
	if errors.Is(err, sdk.ErrUnreachable) {
		return fmt.Errorf("probe the server link: %w", err)
	}

	if err == nil {
		_ = answer.Body.Close()
	}

	return nil
}

func (l *linkConn) run(ctx context.Context, log *slog.Logger) error {
	backoff := l.timing.initialBackoff
	wasReady := false
	logged := false

	for ctx.Err() == nil {
		var wait time.Duration

		wasReady, wait, backoff = l.probeStep(ctx, log, wasReady, logged, backoff)
		logged = true

		if !waitOrDone(ctx, wait) {
			break
		}
	}

	return nil
}

func (l *linkConn) probeStep(
	ctx context.Context,
	log *slog.Logger,
	wasReady, logged bool,
	backoff time.Duration,
) (bool, time.Duration, time.Duration) {
	err := l.probe(ctx)
	if ctx.Err() != nil {
		return wasReady, 0, backoff
	}

	if err == nil {
		l.reachable.Store(true)

		if !wasReady || !logged {
			log.InfoContext(ctx, "server link reachable")
		}

		return true, l.timing.interval, l.timing.initialBackoff
	}

	l.reachable.Store(false)

	if wasReady || !logged {
		log.WarnContext(ctx, "server link unreachable", "error", err, "retry_in", backoff)
	}

	return false, backoff, min(backoff*backoffMultiplier, l.timing.maxBackoff)
}

func waitOrDone(ctx context.Context, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// connections holds the shared resources opened before modules start and closed
// after modules and health stop.
type connections struct {
	release       func()
	stopTelemetry func(time.Duration)
	link          *linkConn
}

// connect locks the data folder, starts telemetry, and prepares the link to the
// server's link.sock. It succeeds even when the server is not up yet.
func connect(
	ctx context.Context,
	log *slog.Logger,
	cfg workerConfig,
	version string,
	lookup func(string) (string, bool),
	timing probeTiming,
) (connections, error) {
	acquire := func(lockCtx context.Context) (ownership.Acquired, string, error) {
		lock, path, err := acquireWorkerFolder(lockCtx, cfg.dataDir, log)

		return ownership.Acquired{Lock: lock}, path, err
	}

	_, release, err := ownership.Take(ctx, acquire, nil, false, log)
	if err != nil {
		return connections{}, fmt.Errorf("acquire data folder lock: %w", err)
	}

	providers, err := telemetry.New(ctx, programName, version, lookup)
	if err != nil {
		release()

		return connections{}, fmt.Errorf("start telemetry: %w", err)
	}

	conn := connections{
		release: release, stopTelemetry: nil, link: newLinkConn(cfg.linkSocket, timing),
	}
	if providers != nil { // Nil when nothing collects telemetry.
		conn.stopTelemetry = providers.Stop
	}

	return conn, nil
}

// close flushes telemetry, and releases the folder lock last.
func (c connections) close() {
	if c.stopTelemetry != nil {
		c.stopTelemetry(telemetryStopLimit)
	}

	if c.release != nil {
		c.release()
	}
}
