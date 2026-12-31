// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The thread that writes a share of the Markdown copies.
import { parentPort, workerData } from "node:worker_threads"
import { copyPage } from "./index.mjs"

const { entries, site, registry } = workerData
const components = registry ? (await import(registry)).default : undefined
parentPort.postMessage(entries.map(entry => copyPage(entry, site, components)).filter(Boolean))
