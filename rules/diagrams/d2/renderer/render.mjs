// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { execFileSync, spawnSync } from "node:child_process"
import { createHash } from "node:crypto"
import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

const binary = fileURLToPath(new URL("./d2", import.meta.url))
const rasterizer = fileURLToPath(new URL("./rasterize.mjs", import.meta.url))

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

function rasterizeWithSharp(svg, png) {
  execFileSync(process.execPath, [rasterizer, svg, png])
}

// Renders are synchronous, because Sätteri's Markdown visitors are.
// `version` names what else shapes the images, such as the rasterizer's.
export function createRenderer({ directory, palettes, version, rasterize = rasterizeWithSharp }) {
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
