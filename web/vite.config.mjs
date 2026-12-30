import { resolve } from 'node:path'
import { defineConfig } from 'vite'

// Vite's native resolver follows the links of Bazel's sandbox out of it, and then can't name the page
// that it writes. The page therefore keeps the path that it has in the sandbox.
const keepPage = {
  name: 'keep-page',
  apply: 'build',
  enforce: 'pre',
  resolveId: (id) => (id.endsWith('/index.html') ? resolve('index.html') : null),
}

export default defineConfig({
  plugins: [keepPage],
  // The token package imports a JSON asset by URL. Let Vite transform those imports as it serves them.
  optimizeDeps: { exclude: ['@afakt/tokens'] },
})
