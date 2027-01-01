// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The thread that draws PNG files. It loads sharp once, and draws several at a time.
import { workerData } from "node:worker_threads"
import { toPng } from "./render.mjs"

const { port, pending } = workerData

port.on("message", async ({ svg, png }) => {
  try {
    await toPng(svg, png)
  } catch (error) {
    port.postMessage({ png, error: svg + ": " + error })
  }
  Atomics.sub(pending, 0, 1)
  Atomics.notify(pending, 0)
})
