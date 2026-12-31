// `bazel run //web:dev`: Vite's development server on the sources in the workspace, so edits reload.
import { lstatSync, realpathSync, symlinkSync, unlinkSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { parseArgs } from 'node:util'
import { createServer } from 'vite'

export async function startDevServer(root, { port, cacheDir = join(tmpdir(), 'afakt-web-vite') } = {}) {
  const server = await createServer({ root, cacheDir, server: { port, strictPort: port !== undefined } })
  return server.listen()
}

if (import.meta.main) {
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

  const { values } = parseArgs({ options: { port: { type: 'string' } } })
  const server = await startDevServer(root, { port: values.port === undefined ? undefined : Number(values.port) })
  server.printUrls()
}
