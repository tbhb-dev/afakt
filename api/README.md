<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# API

This folder is the one source for the resources and operations of afakt's API. Look here before you add one. Each group of the server's API has its files in `api/server/<group>/v1`, and new operations go under `/api/v1/<group>`. Some paths that the server already has don't start with their group's name, such as `/api/v1/agent-launches`. Each folder has a README whose `title` and `description` say what it covers. The documentation site builds [its API pages](../docs/src/records/api.ts) from these folders, so don't write those pages by hand.

Put a file that more than one of the server's groups uses in `server/v1`, and one that the server shares with the guest or with events in `core/v1`. `server/v1` and `guest/v1` also still hold older files by the program that serves them. Move nothing out of them without a design that says where it goes.
