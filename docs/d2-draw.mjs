// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The program of one image action, see d2-images.bzl. Its arguments are the output folder, and
// then a name and a path for the `.d2` file and for each of its imports.
import { tmpdir } from "node:os"
import { resolve } from "node:path"
import { drawImages } from "@afakt/starlight-d2/images"

// An action has no home folder, and fontconfig warns for each PNG without a cache.
process.env.XDG_CACHE_HOME = tmpdir()
const root = process.env.JS_BINARY__EXECROOT
const [out, ...args] = process.argv.slice(2)
const files = []
for (let i = 0; i < args.length; i += 2) files.push([args[i], resolve(root, args[i + 1])])
await drawImages(resolve(root, out), files)
