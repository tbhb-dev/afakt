// `bazel run //web:dev`: Vite's development server on the sources in the workspace, so edits reload.
import { lstatSync, realpathSync, symlinkSync, unlinkSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

const workspace = process.env.BUILD_WORKSPACE_DIRECTORY
if (!workspace) throw new Error('//web:dev runs under `bazel run`')
const root = join(workspace, 'web')
// Vite resolves packages from the sources, so link the built ones there, unless a local install has its own.
const built = join(process.env.JS_BINARY__RUNFILES, '_main/web/node_modules')
const linked = join(root, 'node_modules')
const found = lstatSync(linked, { throwIfNoEntry: false })
if (!found || found.isSymbolicLink()) {
  if (found) unlinkSync(linked)
  symlinkSync(realpathSync(built), linked, 'junction')
}

const vite = createRequire(join(linked, 'vite')).resolve('vite')
const { createServer } = await import(pathToFileURL(vite).href)
const server = await createServer({
  root,
  // Bazel's output tree is read-only, so Vite's cache goes elsewhere.
  cacheDir: join(tmpdir(), 'afakt-web-vite'),
})
await server.listen()
server.printUrls()
