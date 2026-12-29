// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { execFileSync, spawnSync } from "node:child_process"
import { createHash } from "node:crypto"
import fs from "node:fs"
import { createRequire } from "node:module"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { MessageChannel, receiveMessageOnPort, Worker } from "node:worker_threads"

const binary = fileURLToPath(new URL("./d2", import.meta.url))

function overrides(values) {
  const prefix = "docs.diagram."
  const slots = Object.entries(values)
    .filter(([name]) => name.startsWith(prefix))
    .map(([name, color]) => name.slice(prefix.length).toUpperCase() + ": " + JSON.stringify(color))
  return "\nvars: { d2-config: { theme-overrides: { " + slots.join("; ") + " } } }"
}

export function renderPlan(version, source, inputs, palettes) {
  const themes = { light: overrides(palettes.light), dark: overrides(palettes.dark) }
  const hash = createHash("sha256").update(JSON.stringify([version, themes, source, inputs])).digest("hex")
  return { hash, themes }
}

// D2 imports can spread a file (...@flow) or select a key (x: @flow.key).
function imports(source, folder, files, dependencies) {
  for (const match of source.matchAll(/(?:^|[:;{]|\.\.\.)[ \t]*@(?:"([^"]+)"|'([^']+)'|([^\s;#}]+))/gm)) {
    const name = match[1] ?? match[2] ?? match[3].replace(/(\.[^./]+)+$/, "")
    const file = path.resolve(folder, name.endsWith(".d2") ? name : name + ".d2")
    if (files.has(file)) continue
    dependencies.add(file)
    // Keep missing paths watched and let D2 report the import location.
    if (!fs.existsSync(file)) continue
    const text = fs.readFileSync(file, "utf8")
    files.set(file, text)
    imports(text, path.dirname(file), files, dependencies)
  }
}

// One thread for each process draws the PNG files while this one goes on, because a new
// Node process for each PNG costs far more than the PNG.
function createRasterizer() {
  const pending = new Int32Array(new SharedArrayBuffer(4))
  const queued = new Set()
  let port
  function start() {
    // sharp needs the main thread to load it before another thread does.
    createRequire(import.meta.url)("sharp")
    const { port1, port2 } = new MessageChannel()
    const workerData = { port: port2, pending }
    new Worker(new URL("./rasterize.mjs", import.meta.url), { workerData, transferList: [port2] }).unref()
    return port1
  }
  return {
    draw(svg, png) {
      if (queued.has(png)) return
      queued.add(png)
      port ??= start()
      Atomics.add(pending, 0, 1)
      port.postMessage({ svg, png })
    },
    finish() {
      for (let left; (left = Atomics.load(pending, 0)) > 0;) {
        if (Atomics.wait(pending, 0, left, 60_000) === "timed-out") throw new Error("No PNG from " + [...queued].join(", "))
      }
      queued.clear()
      const failed = port && receiveMessageOnPort(port)
      if (failed) throw new Error(failed.message)
    },
  }
}

const rasterizer = createRasterizer()

// Renders are synchronous, because Sätteri's Markdown visitors are.
// `version` names what else shapes the images, such as the rasterizer's.
export function createRenderer({ directory, palettes, version, rasterize = rasterizer.draw }) {
  const versions = [execFileSync(binary, ["--version"], { encoding: "utf8" }).trim(), version]

  function draw(source, folder, location, dependencies) {
    const files = new Map()
    imports(source, folder, files, dependencies)
    const inputs = [...files].map(([file, text]) => [path.relative(folder, file), text])
    const { hash, themes } = renderPlan(versions, source, inputs, palettes)
    const images = []
    for (const [mode, theme] of Object.entries(themes)) {
      const svg = path.join(directory, hash + "-" + mode + ".svg")
      const png = path.join(directory, hash + "-" + mode + ".png")
      if (!fs.existsSync(svg)) {
        const result = spawnSync(binary, ["-", "-"], {
          cwd: folder, input: source + theme, encoding: "utf8", maxBuffer: 32 * 1024 * 1024,
        })
        if (result.error) throw result.error
        if (result.status !== 0) {
          const offset = Number(result.stderr.match(/-:(\d+):/)?.[1] ?? 0)
          throw new Error(location(offset) + " " + result.stderr)
        }
        fs.writeFileSync(svg, result.stdout)
      }
      if (!fs.existsSync(png)) rasterize(svg, png)
      images.push(svg, png)
    }
    return images
  }

  return {
    /** Waits for the PNG files that the default PNG step still draws. */
    finish: rasterizer.finish,
    render({ source, folder, location }) {
      const dependencies = new Set()
      try {
        return { images: draw(source, folder, location, dependencies), dependencies }
      } catch (error) {
        // A watcher needs the imports of a failed render to see their repair.
        throw Object.assign(error, { dependencies })
      }
    },
  }
}
