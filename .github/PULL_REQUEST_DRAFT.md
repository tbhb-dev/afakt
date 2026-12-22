---
base: main
draft: false
---

# fix(workload): authenticate supervisor control requests

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

Listen on the workload control socket before starting the VM. Require a random 32-byte key before dispatching any control operation. Persist the key in the owner-only boot record and reload it when adopting a supervisor, including when the worker restarts or a local command reconnects.

Use a constant-time key comparison and a bounded read deadline. Log accept errors and resume accepting connections. A stalled client does not block the next connection.

A same-user process that can read the private boot record can still obtain the key. The key protects against sandboxed processes that cannot open that file. Live supervisors launched before this change have no key and must be restarted.

## Verification

- Authentication test passed on macOS, including an injected accept error, a wrong key, and a stalled connection alongside an authenticated request.
- Signed macOS VM supervisor: `TestTrial` passed with a connection made during launch and closed without a key, followed by guest health, execution, archive extraction, and shutdown.
- Signed macOS VM supervisor: `TestRestart` passed with the same guest boot ID across worker processes. Both test workloads exited.
- Accept error injection exercises the listener and a successful subsequent authenticated connection in a unit test. The real VM trial does not inject an accept error.

Issue: tbhb-dev/afakt#470
