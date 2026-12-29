// The scripts and style sheets that dist/index.html names, compressed one by one with gzip -9.
import { readFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'

const LIMITS = { js: 200 * 1024, css: 50 * 1024 }
const [dist] = process.argv.slice(2)
const page = readFileSync(`${dist}/index.html`, 'utf8')
const loaded = new Set([...page.matchAll(/(?:src|href)="\/([^"]+\.(?:js|css))"/g)].map(([, file]) => file))

for (const [kind, limit] of Object.entries(LIMITS)) {
  const files = [...loaded].filter((file) => file.endsWith(`.${kind}`))
  const bytes = files.reduce((sum, file) => sum + gzipSync(readFileSync(`${dist}/${file}`), { level: 9 }).length, 0)
  console.log(`${kind}: ${bytes} of ${limit} bytes after gzip, in ${files.length} files`)
  // No file at all means that the page changed its form, and nothing got measured.
  if (files.length === 0 || bytes > limit) process.exitCode = 1
}
