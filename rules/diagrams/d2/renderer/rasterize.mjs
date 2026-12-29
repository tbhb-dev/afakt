// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The thread that draws PNG files. It loads sharp once, and draws several at a time.
import { rename } from "node:fs/promises"
import { workerData } from "node:worker_threads"

const { port, pending } = workerData

port.on("message", async ({ svg, png }) => {
  try {
    const { default: sharp } = await import("sharp")
    // A process that ends early leaves no half-written PNG, which the next one would reuse.
    await sharp(svg).png().toFile(png + ".part")
    await rename(png + ".part", png)
  } catch (error) {
    port.postMessage(svg + ": " + error)
  }
  Atomics.sub(pending, 0, 1)
  Atomics.notify(pending, 0)
})
