// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A large diagram takes over a minute to draw on a busy machine, which is slow and not hung. A
// drawing thread that fails fails the build with its own error and the diagram's name.

import assert from "node:assert/strict"
import { mkdtempSync, readdirSync, writeFileSync } from "node:fs"
import { join } from "node:path"
import { createRasterizer, createRenderer } from "@afakt/starlight-d2"
import { drawImages } from "@afakt/starlight-d2/images"
import { light, dark } from "@afakt/tokens/values"

const folder = mkdtempSync(join(process.env.TEST_TMPDIR, "d2-"))
writeFileSync(join(folder, "a.d2"), "a -> b\n")
const drawn = () => mkdtempSync(join(process.env.TEST_TMPDIR, "drawn-"))

// A machine where each drawing takes five minutes: a shorter wait for a thread runs out.
const wait = Atomics.wait
Atomics.wait = (array, index, value, limit) => limit < 300_000 ? "timed-out" : wait(array, index, value, limit)

// An image action has no limit of its own.
const action = drawn()
await drawImages(action, [["a.d2", join(folder, "a.d2")]])
assert.equal(readdirSync(action).filter(name => name.endsWith(".png")).length, 2)

// The site's build waits on its thread, for longer than that.
const site = createRasterizer()
const render = (rasterizer, directory = drawn()) => createRenderer({ directory, palettes: { light, dark }, version: "test", rasterize: rasterizer.draw })
  .render({ source: "a -> b", folder, location: line => "page.md:" + line })
render(site)
site.finish()
Atomics.wait = wait

// A thread that fails to start, throws later or ends early, and then the next one of the same build.
for (const [code, error] of [
  ["throw new Error('no start')", /page\.md:1 .*-light\.png.*: Error: no start/],
  ["setTimeout(() => { throw new Error('thrown later') }, 50); setInterval(() => {}, 50)", /page\.md:1 .*: Error: thrown later/],
  ["process.exit(3)", /page\.md:1 .*: exit code 3/],
]) {
  const failing = createRasterizer({ script: "data:text/javascript," + code, limit: 30_000 })
  for (let time = 0; time < 2; time++) {
    render(failing)
    assert.throws(() => failing.finish(), error)
  }
}

// A wait that runs out names only the files that are still missing.
const idle = "data:text/javascript,import { workerData } from 'node:worker_threads'; workerData.port.on('message', () => {})"
const slow = createRasterizer({ script: idle, limit: 50 })
const [done, missing] = ["done.png", "missing.png"].map(name => join(folder, name))
slow.draw("done.svg", done, "done.md:1")
slow.draw("missing.svg", missing, "missing.md:1")
writeFileSync(done, "")
assert.throws(() => slow.finish(), ({ message }) => message === "No PNG from missing.md:1 " + missing)
