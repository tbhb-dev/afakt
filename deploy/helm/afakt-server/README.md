<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The chart of afakt's server

This Helm chart runs `afakt-server` in one pod, with a Service, a ConfigMap, and a ServiceAccount. PostgreSQL, Temporal, and NATS have to exist already. The chart takes their addresses and the names of existing Secrets, and mounts each Secret as a file.

No release has the chart yet. It also has no network policy yet, so any pod in the cluster could reach the server's port, which has no sign-in.

[`values.yaml`](values.yaml) describes each value. Helm refuses to render if a required value is missing or a value is unknown. It also refuses a URL with a password, and a NATS URL with a user. For a URL or an image repository, the message only says that `'not' failed`, so that a password never shows up in it.

The design is [RFC 0004](../../../docs/src/content/docs/knowledge/rfcs/0004-server-on-kubernetes/chart.md). `bazelisk test //test/e2e/chart:chart_test` renders the chart and checks it.
