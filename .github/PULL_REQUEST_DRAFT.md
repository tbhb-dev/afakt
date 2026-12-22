---
base: main
draft: false
---

# feat(workflow): create independent workloads durably

## Why

Workloads need a durable create operation whose state survives a worker restart (tbhb-dev/afakt#510).

## Behavior change

The embedded worker provisions a resource through the workloads table and uses a generation-checked transition to record readiness. The server starts one workflow per workload ID. Failed and cancelled boots request guest cleanup before recording loss. The existing agent launch workflow retains its store.

## Verification

The server tests exercise creation, replay of its recorded history, duplicate start rejection, and failed and cancelled boots against SQLite and the fake VM provider.

Issue: tbhb-dev/afakt#510
