---
type: Guide
title: How to name the unit of a database column
description: Which suffix a numeric column gets for a duration, a size, a rate, money, a count, or a fraction, and which ones to avoid.
x-afakt-id: 01mamhck8mfd1aqds29xvjsgs7
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T18:00:00Z"
---

# How to name the unit of a database column

The [database rules](../../../../../rules/engineering/database.yaml) require a suffix wherever the rest of a name leaves a number's unit unclear. This page lists the suffixes.

## Unit suffixes

Instants keep `_at` and `_until` (`database-005`).

| Quantity | Accepted | Not accepted | Notes |
| --- | --- | --- | --- |
| Duration | `_ms`, `_seconds`, `_days` | `_s`, `_sec`, `_secs`, `_millis`, `_mins`, `_hrs` | Store as `bigint`, never `interval` (`database-058`). Use `_ms` by default for duration columns, and use `_seconds` or `_days` only for coarse settings such as TTLs and retention (`database-059`). |
| Data size | `_bytes` | `_kb`, `_mb`, `_gb`, `_kib`, `_mib` | Bytes only. |
| Rate | `_per_second`, as in `_bytes_per_second` | `_bps`, `_mbps` | `bps` can mean bits or bytes. |
| Money | `_<currency>_micros`, as in `_usd_micros` | `_cents`, `_dollars`, `_microusd` | Matches `database-018`. |
| Count | `_count`, or the noun counted (`_tokens`, `_vcpus`) | `_num`, `_qty`, `_cnt` | |
| Fraction | `_ratio` (0 to 1) | `_pct`, `_percent` | |
