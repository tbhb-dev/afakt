// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { execFileSync, spawnSync } from "node:child_process"
import { createHash } from "node:crypto"
import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { light, dark } from "@afakt/tokens/values"
import sharp from "sharp"

const binary = fileURLToPath(new URL("./d2", import.meta.url))
const fonts = {
  regular: "IBMPlexSans-Regular",
  italic: "IBMPlexSans-Italic",
  bold: "IBMPlexSans-Bold",
  mono: "IBMPlexMono-Regular",
  "mono-bold": "IBMPlexMono-Bold",
  "mono-italic": "IBMPlexMono-Italic",
}
const fontArgs = []
const fontHash = createHash("sha256")
for (const [flag, name] of Object.entries(fonts)) {
  const file = fileURLToPath(import.meta.resolve(`@afakt/tokens/fonts/${name}.ttf`))
  fontArgs.push("--font-" + flag, file)
  fontHash.update(flag).update(fs.readFileSync(file))
}
const fontDigest = fontHash.digest("hex")

// D2 takes whole pixels. Standalone SVGs use the default CSS root size.
function pixels(value) {
  return Math.round(parseFloat(value) * (value.endsWith("rem") ? 16 : 1))
}

function theme(values) {
  const prefix = "docs.diagram."
  const slots = Object.entries(values)
    .filter(([name]) => /^docs\.diagram\.[a-z]+\d+$/.test(name))
    .map(([name, color]) => name.slice(prefix.length).toUpperCase() + ": " + JSON.stringify(color))
  const stroke = pixels(values[prefix + "stroke-width"])
  const corner = pixels(values[prefix + "corner"])
  const shape = pixels(values[prefix + "shape-label"].fontSize)
  const connection = pixels(values[prefix + "connection-label"].fontSize)
  const defaults = [
    `**.style: { stroke-width: ${stroke}; border-radius: ${corner}; font-size: ${shape} }`,
    ...["->", "--", "<->"].map(arrow =>
      `(** ${arrow} **)[*].style: { stroke-width: ${stroke}; font-size: ${connection} }`),
  ]
  return {
    rules: defaults.join("; "),
    pad: pixels(values[prefix + "padding"]),
    colors: "\nvars: { d2-config: { theme-overrides: { " + slots.join("; ") + " } } }",
  }
}

export function renderPlan(version, source, inputs, palettes) {
  const themes = { light: theme(palettes.light), dark: theme(palettes.dark) }
  const hash = createHash("sha256").update(fontDigest)
    .update(JSON.stringify([version, themes, source, inputs])).digest("hex")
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

function render(source, folder, dir, version, dependencies, location) {
  const files = new Map()
  imports(source, folder, files, dependencies)
  const inputs = [...files].map(([file, text]) => [path.relative(folder, file), text])
  const { hash, themes } = renderPlan(version, source, inputs, { light, dark })
  const images = []
  for (const [mode, theme] of Object.entries(themes)) {
    const svg = path.join(dir, hash + "-" + mode + ".svg")
    const fallback = path.join(dir, hash + "-" + mode + ".png")
    if (!fs.existsSync(svg)) {
      const result = spawnSync(binary, [...fontArgs, "--pad", String(theme.pad), "-", "-"], {
        // Put defaults first so explicit styles win. Discount this line in diagnostics.
        cwd: folder, input: theme.rules + "\n" + source + theme.colors,
        encoding: "utf8", maxBuffer: 32 * 1024 * 1024,
      })
      if (result.error) throw result.error
      if (result.status !== 0) {
        const offset = Number(result.stderr.match(/-:(\d+):/)?.[1] ?? 1) - 1
        throw new Error(location(offset) + " " + result.stderr)
      }
      fs.writeFileSync(svg, result.stdout)
    }
    // Sätteri visitors are synchronous. Finish the PNG before Astro imports it.
    if (!fs.existsSync(fallback)) {
      execFileSync(process.execPath, [fileURLToPath(new URL("./rasterize.mjs", import.meta.url)), svg, fallback])
    }
    images.push(svg, fallback)
  }
  return images
}

function integration() {
  const owners = new Map()
  function setup({ config, createCodegenDir, updateConfig }) {
    const dir = fileURLToPath(createCodegenDir())
    fs.mkdirSync(dir, { recursive: true })
    const version = [execFileSync(binary, ["--version"], { encoding: "utf8" }).trim(), sharp.versions]
    updateConfig({ image: { service: { entrypoint: "@afakt/starlight-d2/png" } } })
    config.markdown.processor.options.mdastPlugins.push(({ fileURL }) => {
      const page = fileURLToPath(fileURL)
      const folder = path.dirname(page)
      const dependencies = new Set()
      owners.set(page, dependencies)

      function replace(node, ctx) {
        const fence = node.type === "code"
        if (fence ? node.lang !== "d2" : !node.url.endsWith(".d2") || /^(?:\w+:|\/)/.test(node.url)) return
        const raw = fs.readFileSync(page, "utf8")
        const prefix = raw.match(/^---\r?\n[\s\S]*?\n---\s*/)?.[0] ?? ""
        const line = prefix.split("\n").length - 1 + node.position.start.line
        const file = fence ? page : fileURLToPath(new URL(node.url, fileURL))
        if (!fence) dependencies.add(file)
        const source = fence ? node.value : fs.readFileSync(file, "utf8")
        const images = render(source.trimEnd(), path.dirname(file), dir, version, dependencies,
          offset => page + ":" + (fence ? line + offset : line + " " + node.url + ":" + offset))
        const alt = fence ? node.meta || "Diagram" : node.alt
        const children = [
          { type: "html", value: "<span data-d2>" },
          ...images.map(image => ({ type: "image", url: path.relative(folder, image), alt, title: null })),
          { type: "html", value: "</span>" },
        ]
        ctx.replaceNode(node, fence ? [{ type: "paragraph", children }] : children)
      }
      return { name: "d2", options: { position: true }, code: replace, image: replace }
    })
  }

  function watch({ server: { watcher } }) {
    for (const event of ["add", "change", "unlink"]) {
      watcher.on(event, file => {
        if (event === "unlink") owners.delete(file)
        if (!file.endsWith(".d2")) return
        for (const [page, files] of owners) {
          if (files.has(file)) watcher.emit("change", page)
        }
      })
    }
  }
  return { name: "starlight-d2", hooks: { "astro:config:setup": setup, "astro:server:setup": watch } }
}

export default {
  name: "starlight-d2",
  hooks: {
    "config:setup"({ addIntegration, updateConfig }) {
      updateConfig({ components: { MarkdownContent: "@afakt/starlight-d2/Content.astro" } })
      addIntegration(integration())
    },
  },
}
