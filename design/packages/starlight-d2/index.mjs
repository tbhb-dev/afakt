// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { light, dark } from "@afakt/tokens/values"
import sharp from "sharp"
import { overlay } from "./links.mjs"
import { createRenderer } from "./render.mjs"

export { createRenderer, renderPlan } from "./render.mjs"

function integration(parse) {
  const owners = new Map()
  let renderer
  function setup({ command, config, createCodegenDir, updateConfig }) {
    const dir = fileURLToPath(createCodegenDir())
    fs.mkdirSync(dir, { recursive: true })
    renderer = createRenderer({ directory: dir, palettes: { light, dark }, version: sharp.versions })
    const site = { root: fileURLToPath(new URL("content/docs/", config.srcDir)), base: config.base, parse }
    updateConfig({ image: { service: { entrypoint: "@afakt/starlight-d2/png" } } })
    config.markdown.processor.options.mdastPlugins.push(({ fileURL }) => {
      const page = fileURLToPath(fileURL)
      const folder = path.dirname(page)
      const dependencies = new Set()
      owners.set(page, dependencies)

      function render(diagram) {
        let result
        try {
          result = renderer.render(diagram)
          // Only a build waits until after the content, in `astro:build:start`. `astro dev` reads a
          // page's images at once, and `astro check` can end while a PNG is still being drawn.
          if (command !== "build") renderer.finish()
          return result.images
        } catch (error) {
          result = error
          throw error
        } finally {
          for (const file of result.dependencies) dependencies.add(file)
        }
      }

      function replace(node, ctx) {
        const fence = node.type === "code"
        if (fence ? node.lang !== "d2" : !node.url.endsWith(".d2") || /^(?:\w+:|\/)/.test(node.url)) return
        const raw = fs.readFileSync(page, "utf8")
        const prefix = raw.match(/^---\r?\n[\s\S]*?\n---\s*/)?.[0] ?? ""
        const line = prefix.split("\n").length - 1 + node.position.start.line
        const file = fence ? page : fileURLToPath(new URL(node.url, fileURL))
        if (!fence) dependencies.add(file)
        const source = fence ? node.value : fs.readFileSync(file, "utf8")
        const location = offset => page + ":" + (fence ? line + offset : line + " " + node.url + ":" + offset)
        const images = render({ source: source.trimEnd(), folder: path.dirname(file), location })
        let links
        try {
          links = overlay(fs.readFileSync(images[0], "utf8"), file, site)
        } catch (error) {
          throw new Error(page + ":" + line + (fence ? "" : " " + node.url) + " " + error.message, { cause: error })
        }
        const alt = fence ? node.meta || "Diagram" : node.alt
        let children = [
          { type: "html", value: "<span data-d2>" },
          ...images.map(image => ({ type: "image", url: path.relative(folder, image), alt, title: null })),
          { type: "html", value: "</span>" },
        ]
        // The links are beside the picture, so they stay outside the viewer's link around it.
        if (links.length) {
          children = [
            { type: "html", value: '<span data-d2-links style="display:block;position:relative;width:fit-content;max-width:100%">' },
            ...children,
            { type: "html", value: links.join("") + "</span>" },
          ]
        }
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
  return {
    name: "starlight-d2",
    hooks: { "astro:config:setup": setup, "astro:server:setup": watch, "astro:build:start": () => renderer.finish() },
  }
}

export default function diagrams(parse) {
  return {
    name: "starlight-d2",
    hooks: {
      "config:setup"({ addIntegration, updateConfig }) {
        updateConfig({ components: { MarkdownContent: "@afakt/starlight-d2/Content.astro" } })
        addIntegration(integration(parse))
      },
    },
  }
}
