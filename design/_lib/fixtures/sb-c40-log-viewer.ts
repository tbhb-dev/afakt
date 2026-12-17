import type { LogLine } from '../../components/log-viewer'

function entry(message: string, index: number): LogLine {
  return { iso: new Date(Date.UTC(2026, 11, 14, 15, 8, index * 4)).toISOString(), message }
}

export const build = [
  '$ pnpm build',
  'Checking lockfile against package manifests',
  'Restored 842 packages from the local store',
  'Compiling worker and web client',
  'worker: checking TypeScript declarations',
  'worker: emitted dist/worker.mjs (48 kB)',
  'web: transforming modules',
  'web: 1,462 modules transformed',
  'web: writing dist/assets/build-history-BHbP2K.js (82 kB)',
  'web: writing dist/assets/run-details-Kz8MLa.js (119 kB)',
  'web: generated 24 routes',
  'Verifying asset checksums',
  'Uploading build archive to the release store',
  '\x1b[32mBuild complete\x1b[0m · 3.2 MB',
].map(entry)

export function testLine(index: number) {
  return entry(`PASS  packages/queue/tests/replay/shard-${index % 16} · restored event ${index + 1} in ${index % 19 + 2} ms`, index)
}

export const failures = [
  ...Array.from({ length: 28 }, (_, i) => testLine(i)),
  { ...entry('Queue replay returned two receipts for the same event', 28), error: true },
  entry('    at assertUniqueReceipt (packages/queue/tests/replay.test.ts:184:9)', 29),
  { ...entry('Test command exited with status 1', 30), error: true },
]

export const ansi = [
  '\x1b[90mDEBUG\x1b[0m Opened cache manifest',
  '\x1b[34mINFO\x1b[0m Fetching dependencies',
  '\x1b[36mGET\x1b[0m /artifacts/latest',
  '\x1b[33mWARN\x1b[0m Cache entry expired',
  '\x1b[31mMISS\x1b[0m No compatible archive',
  '\x1b[32mPASS\x1b[0m Rebuilt from source',
].map(entry)
