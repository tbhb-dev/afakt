# Driver and workload tests under load

At `579dec05`, a late acknowledgment can close a guest connection and interrupt other workload calls. A controlled probe reproduced this fault in the current guest protocol. The boot failure that prompted the probe occurred once in the baseline. Under load, the destroy test counted unrelated children as VM processes.

## Results

Across 21 packages, the survey covers 159 top-level tests and fuzz suites. Both columns count failures in 200 attempts per test. A test counts once per attempt even if it fails more than one check. During the baseline, packages ran concurrently without added workers. Other work on the host and the tests themselves could still compete for resources. These counts combine the effects of CPU load and concurrent forks.

| Package | Test | Baseline | Under load |
| --- | --- | ---: | ---: |
| `cloudhypervisor/boottest` | `TestBoot/run_and_shut_down` | 1 | 0 |
| `cloudhypervisor/boottest` | `TestBoot/destroy` | 0 | 46 |
| `guest/runtime` | `TestStopContainersTerminatesThenKills` | 0 | 2 |
| `guest/hostconn/hosttest` | `TestTunnelCloseDelivers` | 0 | 2 |
| `config` | `TestLinuxRuntime` | 199 | 199 |
| `guest/dns` | `TestAnswers` | 35 | 28 |
| `guest/dns` | `FuzzQuestion` | 32 | 27 |
| `guest/runtime` | `TestCommandsKeepNoFilesOpen` | 1 | 17 |
| `cloudhypervisor` | `TestStartFailures` | 3 | 3 |
| `vmimage` | `TestSilence` | 2 | 6 |
| `vmimage` | `TestImageSlowRegistry` | 3 | 1 |
| `vmimage` | `TestImageStoppedRegistry` | 1 | 0 |

Under load, ten top-level tests or fuzz suites failed at least once, compared with nine in the baseline. For `TestBoot`, the table separates the two failing cases. The race detector flagged the resume fixture in a pilot and a separate probe. It didn't flag a race in either measured run.

Repository checks overlapped part of the loaded run.

Package names omit `internal/` and, for outbound adapters, `adapter/outbound/`. Each finding has a proposed issue title and description. The estimates include test code.

## Keep a late acknowledgment from closing the guest connection

### Description

A guest that waits a second for the host to accept a stream can lose every call on the same connection. In the boot test, the guest lost the image request. A workload that opens a Git connection can trigger the same session timeout.

### Evidence

The published guest fetched its image through a reverse `Mirror` stream. The host saw `EnsureImage: read length: EOF` after the guest answered its health check. Delaying the host's reverse stream handler by 3.5 seconds reproduced that error in three of three boots. Without a trace of the acknowledgments, the original cause remains unconfirmed.

The current guest mounts an image from disk. It still opens streams for Git in `internal/guest/pid1/init_linux.go`. In `internal/guest/rpc/session.go`, `New` sets the guest's `StreamOpenTimeout` to one second. In `vendor/github.com/hashicorp/yamux/session.go`, `AcceptStream` sends the acknowledgment and `setOpenTimeout` closes the session if it comes late.

A separate probe paired two current sessions over `net.Pipe` and opened a Git stream. With a 100 ms delay before the host accepted, all three sessions remained open at 1.7 seconds. With a 1.3-second delay, all three closed after 1.00 seconds.

**Proposed fix** (40 to 60 lines). Bound the wait for each guest call without closing the session, and test that another call completes after a late acknowledgment.

## Check the runtime warning in a fresh process

### Description

`TestLinuxRuntime` expects a warning about the missing runtime directory on every run. The first call consumes the process's one warning. Later runs fail even though the runtime directory has the right permissions. This affects the test alone.

### Evidence

In `internal/config/folders_linux.go`, `SocketPath` uses a package variable of type `sync.Once`. At `folders_linux_test.go:172`, the later captures contained the permission repair message but lacked `XDG_RUNTIME_DIR`. With `-test.count=3`, the test passed once and failed twice. It passed in all three fresh processes.

**Proposed fix** (15 to 25 lines). Run the warning check in a subprocess and keep both socket calls there to verify that the warning appears once.

## Pick a free port for both DNS transports

### Description

`TestAnswers` and `FuzzQuestion` ask the kernel for a free UDP port, then try to listen on the same TCP port. A TCP socket can already own it. Both fail before sending a query. The guest's configured address uses port 53. This collision affects the fixture.

### Evidence

The shared fixture in `internal/guest/dns/server_test.go` calls `Listen` with `127.0.0.1:0`. The calls at lines 81 and 263 reported `listen for DNS over TCP` and `bind: address already in use`. In `server.go:33–41`, the UDP bind succeeds before the TCP bind fails. A search for callers found only this fixture using port zero.

**Proposed fix** (10 to 15 lines). In the fixture, retry a bounded number of times on `EADDRINUSE` and report other errors at once.

## Wait for the fake launcher to write before canceling startup

### Description

`TestStartFailures` expects console output before a deadline that starts before the fake launcher runs. A busy host can cancel startup before the first write or during the flood. The test then blames the driver for missing output.

### Evidence

In `internal/adapter/outbound/cloudhypervisor/driver_linux_test.go`, the hang case allows 500 ms and the flood case allows two seconds. One hang returned an empty tail. In a flood failure, the console contained the 38-byte banner out of the expected 1,048,576 bytes. Delaying its first write by 2.5 seconds reproduced both missing tails twice in two runs.

**Proposed fix** (20 to 35 lines). Have the launcher signal when it finishes writing, cancel the hanging start then, and keep a separate deadline for a stuck test.

## Control the clock in the HTTP silence test

### Description

`TestSilence` schedules a byte every 100 ms and expects the client to receive each within 300 ms. A late server or reader can trip the timer during a response that the test means to keep alive. The client enforces its configured limit.

### Evidence

The baseline stopped at three and four of eight bytes in `internal/adapter/outbound/vmimage/failure_test.go:144`. In `registryhttp/registry.go`, the timer starts before the request and resets when the client reads data. A 600 ms pause before the first byte triggered the same silence error in three of three trials.

**Proposed fix** (25 to 40 lines). Exercise the timer with an in-memory response and a controlled clock to check both progress and a stalled read.

## Separate registry progress from scheduling delays

### Description

`TestImageSlowRegistry` gives the entire request a one-second silence limit and pauses 200 ms before each chunk. It assumes that resolution and every read get enough time to run. The test can fail before the registry even starts the layer.

### Evidence

In `vmimage/image_test.go:146–158`, the fixture sets the same limit for every request. One baseline failure named `resolve` and two named the layer digest. All reported that no data arrived. Raising the simulated pause to 1.2 seconds reproduced the error in three of three trials.

**Proposed fix** (20 to 30 lines). Use a controlled transport and clock to show that each read extends the deadline even when the whole transfer outlasts it.

## Make the resume test wait for a partial layer

### Description

`TestImageStoppedRegistry` treats any silence timeout as proof that the client saved half the layer. If nothing arrived, the retry requests the whole layer. The test can also replace the registry callback while the first handler reads it. Both faults belong to the fixture.

### Evidence

At `vmimage/image_test.go:193` the retry succeeded with an empty range instead of `bytes=12-`. In `cache.go:320–343`, the offset comes from the file size. Delaying the first layer write by 1.3 seconds reproduced the empty range three times in three attempts.

The race detector also caught the write to `Intercept` at `image_test.go:183` against the read at `vmimagetest/registry.go:145` in a pilot and in the delay probe. At that point the handler has released the mutex. These extra trials fall outside the table.

**Proposed fix** (25 to 40 lines). Install one synchronized handler before fetching, wait for the partial write before triggering the stall, and record the retry range through a channel.

## Wait for the last temporary pipe to close before checking for leaks

### Description

`TestCommandsKeepNoFilesOpen` scans file descriptors as soon as all commands report deletion. The goroutine that copies input can still hold a temporary read end of the pipe. An ordinary command can pass through this state. The evidence points to a premature test assertion.

### Evidence

The failure at `guest/runtime/exec_linux_test.go:268` named `one-stdin (deleted)`. A probe ran one command per trial and saw the same path in 3 of 5,000 trials without added delays. All three descriptors had flags `02104000` (read only with `O_NONBLOCK`) and disappeared within 4.3 ms.

In the vendored `containerd/v2/pkg/cio/io_unix.go`, `copyIO` waits for output but excludes the input goroutine from its wait group. Both that goroutine and process deletion can close stdin. While the writer opens, `containerd/fifo/fifo.go:238–264` opens a temporary reader to unblock it.

Delaying the writer's open notification by 10 ms and the temporary close in the input goroutine by 100 ms reproduced the observation in 20 of 20 trials. The descriptors disappeared within 93 ms.

**Proposed fix** (15 to 25 lines). Check the test directory's descriptors again until they close or a short deadline expires, and fail with the paths that remain.

## Limit the destroy check to processes that belong to the VM

### Description

`TestBoot/destroy` counts unrelated children of the test process as parts of the VM. A fork loop can reap a child between enumeration and inspection. The test then fails before asking the driver to destroy the VM. This failure requires a concurrent child in the fixture.

### Evidence

In `cloudhypervisor/boottest/boot_linux_test.go`, `destroyRunning` calls `hold(t, os.Getpid())`. The helper lists every descendant and opens a descriptor for each process ID. In a separate trace, the lookup failed with `ESRCH` in five of eight trials. All five missing IDs matched children of the fork loop.

**Proposed fix** (20 to 35 lines). Start the VM in a dedicated helper process and inspect its descendants, as the test for killing the starter does.

## Measure the shutdown grace periods without scheduling delays

### Description

`TestStopContainersTerminatesThenKills` rejects a stop that takes more than 2.5 seconds even if the process receives termination and the guest writes to `cgroup.kill`. A busy machine can delay the polling loop beyond that allowance. These failures concern the test's time bound.

### Evidence

The fixture keeps a process ID in a file after the process exits. In `guest/runtime/stop_linux.go`, two separate waits allow 500 ms and one second. Each iteration reads the directory tree before checking the clock. A pause can extend either wait. At `stop_linux_test.go:82`, the checks for `SIGTERM` and `cgroup.kill` passed before the test reported 3.43 and 5.20 seconds.

**Proposed fix** (25 to 40 lines). Test the grace periods with a controlled clock and check the signal and `cgroup.kill` file separately with a real child.

## Give each tunnel operation its own deadline

### Description

`TestTunnelCloseDelivers` starts a five-second deadline on both ends before writing, closing, reading, and replying. A slow transfer can leave the reply with an expired deadline. The test fails on a timeout before it can finish checking delivery.

### Evidence

At `guest/hostconn/hosttest/tunnel_test.go:115–116`, both deadlines start at connection setup. The caller tries 100 uploads of 100 KiB per case. In the loaded run, line 268 reported pipe timeouts after 16,384 and 81,920 bytes and TCP write timeouts on the reply. Even the reply has to finish within that window despite the pauses between reads. A timeout alone doesn't show lost bytes after a successful close.

In the baseline all four cases passed 200 times. Under load, `slow` failed 2/200, `half-close` and `half-close-slow` each failed 1/200, and `close` passed 200/200. The failures overlapped in two parent runs.

**Proposed fix** (10 to 20 lines). Renew the deadline before each operation and bound the whole test separately.

## Failures confined to the pilot

Before the survey, a trial with up to 65 test processes put the host under memory pressure. Some processes panicked. The harness stopped the trial before it finished. Each denominator counts recorded results for that test. All tests in this section passed 200/200 in the baseline and 200/200 under load.

### Separate command completion from the interrupt deadline

#### Description

In `localworkload`, `TestExecInterrupt` failed 11/171 times. A delayed exit notification can make the command report a forced stop after the shell has handled the signal. Ordinary workloads can encounter the same result.

#### Evidence

One shell printed `got`, but the guest recorded `INT KILL` after 3.007 seconds. In `exec.go:172–200`, a three-second timer competes with the completion notification. A further second without completion produces the warning that the command may still run. The log doesn't establish whether the process had exited before escalation.

**Proposed fix** (25 to 40 lines). Coordinate completion and escalation in a fake process test, including the case where both become ready together.

### Separate launcher scheduling from driver checks

#### Description

In `cloudhypervisor`, `TestDestroy` failed 8/95 times, `TestDestroyAfterShutdown` 1/96, `TestEndOfVM` 1/95, and `TestSocketPathLimit` 3/97. The fake launcher missed deadlines before the tests could verify exit behavior or path length.

#### Evidence

The ten-second start limit expired with an empty console. Even the valid 107-byte socket case hit it. Some initial destroy calls also missed the test's one-second limit. A real start can time out under starvation. These logs don't implicate path handling or exit classification.

**Proposed fix** (20 to 35 lines). Synchronize the launcher fixture with the tests and check timeout behavior separately from exit and path behavior.

### Give the tunnel fixture time to connect and close

#### Description

In `hosttest`, `TestTunnelChurn` failed 3/26 times, `TestTunnelCutOffResets` 1/34, and `TestTunnelRefusalsAndReset` 1/34. The fixture's five-second deadlines expired or the HTTP/2 session ended during setup.

#### Evidence

Churn produced a pipe timeout. During the cutoff check, a read timed out instead of reporting a reset. A panic at `tunnel_test.go:105` came from a failed connection during the refusal test. Why the session ended remains unclear.

**Proposed fix** (15 to 25 lines). Give each operation a fresh deadline and report the connection error with the session's end reason before testing reset behavior.

### Check guest call deadlines with a controlled clock

#### Description

In `guest/rpc`, `TestStalledHandler` failed 7/200 times, `TestMissingHeader` 9/200, `TestWatchdog` 4/200, `TestLongExec` 5/200, and `FuzzServeStream` 1/158. The tests depend on real time even over in-memory connections.

#### Evidence

The first three check a one-to-two-second window. One watchdog took 23.20 seconds. During the long command, the read hit its three-second deadline. A five-second timeout looked like an open stream to the fuzz helper. Elapsed time alone can't separate a scheduler pause from a late handler.

**Proposed fix** (30 to 50 lines). Run the in-memory exchanges with a controlled clock and keep a separate limit for a hung test.

### Keep registry timeouts out of image validation tests

#### Description

Registry resolution timed out before the tests could check the response. In `vmimage`, `TestArchive` and `TestRejectedArchives` failed 2/143 and 2/142 times, respectively. In `vmprovider`, `TestHalfWrittenFolder` failed 1/87 times.

#### Evidence

The other counts in `vmimage` were `TestFetchCore` 1/143, `TestFetchHidesCredentials` 1/143, `TestImageRefused` 1/141, `TestImageSecondFetchDownloadsNothing` 2/143, and `TestRejectedArchiveLayers` 1/143. The errors said `resolve: no data arrived within the time limit`. In the folder case, the test expected a verification error after the fetch. A real request can exceed the default 30-second silence limit too.

Go also marked concurrent tests as failed during the registry callback race. For `TestUnpack` (1/144), `TestImageDamagedPartialFile` (1/142), and `TestImageWrongDigest` (1/143), the logs show only this diagnostic. Both stacks point to the resume fixture.

**Proposed fix** (30 to 50 lines). Use an in-memory transport for validation cases and use a synchronized handler in the resume fixture.

## How to repeat the survey

Use Linux on amd64 with 32 logical CPUs, Go 1.27.5, `CGO_ENABLED=1`, `GOMAXPROCS=4`, and `GORACE=atexit_sleep_ms=0`. Compile with `go test -race -c` and run each binary in its package directory with `-test.v -test.count=N`. Count final results for each top-level test and fuzz seed suite. Both conditions used the same split across processes.

| Processes per package | Repetitions per process | Packages |
| ---: | ---: | --- |
| 1 | 200 | `config`, `process`, `imagecache`, `vmprovider`, `vmprovidertest`, `capture`, `hostconn`, `launch`, `pid1`, `proxy` |
| 2 | 100 | `dns`, `hosttest`, `tasklog`, `TestKernelMounts` |
| 4 | 50 | `files`, `vmimage`, `rpc`, `runtime` |
| 5 | 40 | `imagedisk` |
| 8 | 25 | `cloudhypervisor`, `localworkload` |
| 200 | 1 | `cloudhypervisor/boottest`, four processes at a time |

For the loaded run, the harness pinned one CPU worker to each logical CPU. A temporary Go overlay added a loop inside each test process. It called `syscall.ForkExec` on `/bin/true`, waited for that child, slept 2 ms, and repeated. Helpers ran without this loop. This follows [the fork experiment](https://github.com/tbhb-dev/afakt/pull/1049) with a different worker count.

Bazel supplied the generated guest types, both launchers, and Cloud Hypervisor. The builds used `//api/guest/v1:all`, `//cmd/afakt-launch:launch_amd64`, `//cmd/afakt-workload`, and `@cloud_hypervisor//file`. The test binaries used the launcher paths from the Bazel targets' environment settings. To avoid repeated downloads, a setup overlay populated each boot test's cache with verified blobs from the pinned images.

A separate run exercised `TestKernelMounts` with a static race binary, the pinned guest kernel, KVM, and `mkfs.erofs` 1.9.1. It skips without a kernel.

Because the kernel refused its user namespace, `TestRootWithoutShellOrLibc` skipped all 200 attempts in each run. Linux excluded the Darwin and Windows files. See [the owner lock](https://github.com/tbhb-dev/afakt/issues/1055) and [the TestAdopt race](https://github.com/tbhb-dev/afakt/issues/1056).

This revision lacks `internal/support/folders`. The folder tests live in `internal/config`. The packages `driver/macos`, `driver/secret`, `vmimage/vmimagetest`, and `guest/workspace` have no tests.
