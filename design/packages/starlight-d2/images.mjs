// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Finished images, which a build step draws from one `.d2` file at a time. The site and that
// step share a renderer, so both name an image alike, and the site finds what's drawn.

import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import { light, dark } from "@afakt/tokens/values"
import sharp from "sharp"
import { createRenderer, toPng } from "./render.mjs"

export const siteRenderer = (directory, rasterize) =>
  createRenderer({ directory, palettes: { light, dark }, version: sharp.versions, rasterize })

// The site's folder `d2-images` holds one folder of images for each `.d2` file.
export function takeFinished(root, directory) {
  const finished = new URL("d2-images/", root)
  if (!fs.existsSync(finished)) return
  for (const folder of fs.readdirSync(finished)) {
    const from = new URL(folder + "/", finished)
    for (const name of fs.readdirSync(from)) {
      const to = path.join(directory, name)
      // Two files with the same source have images with the same names.
      if (!fs.existsSync(to)) fs.copyFileSync(new URL(name, from), to)
    }
  }
}

// Draws one `.d2` file into `out`. `files` has a name and a path for that file, and then for
// each of its imports. D2 sees only copies of these, under their names, so it can't read a
// file that the build doesn't watch, with or without a sandbox. The program has nothing else to
// do, so it draws without a thread, and takes as long as the drawing does.
export async function drawImages(out, files) {
  const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "d2-"))
  const at = name => path.join(scratch, name)
  try {
    for (const [name, from] of files) {
      fs.mkdirSync(path.dirname(at(name)), { recursive: true })
      fs.copyFileSync(from, at(name))
    }
    const [[name]] = files
    const drawings = []
    const renderer = siteRenderer(out, (svg, png) => drawings.push(toPng(svg, png)))
    try {
      const source = fs.readFileSync(at(name), "utf8").trimEnd()
      renderer.render({ source, folder: path.dirname(at(name)), location: line => name + ":" + line })
    } catch (error) {
      const declared = new Set(files.map(([file]) => at(file)))
      const missing = [...error.dependencies].filter(file => !declared.has(file))
      if (!missing.length) throw error
      const names = missing.map(file => path.relative(scratch, file)).join(", ")
      throw new Error(`${name} imports ${names}, which the build file doesn't declare`, { cause: error })
    }
    await Promise.all(drawings).catch(error => {
      throw new Error(name + ": " + error.message, { cause: error })
    })
  } finally {
    fs.rmSync(scratch, { recursive: true, force: true })
  }
}
