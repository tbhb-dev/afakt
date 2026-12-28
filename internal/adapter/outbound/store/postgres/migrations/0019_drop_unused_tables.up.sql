-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- No program ever wrote to these. A table comes before the ones that it refers to.
-- IF EXISTS is missing on purpose: in another program's database, this fails and
-- changes nothing.
DROP TABLE workload_execs;
DROP TABLE workloads;
DROP TABLE workspaces;
DROP TABLE workers;
DROP TABLE outbox_messages;
DROP TABLE idempotency_keys;
