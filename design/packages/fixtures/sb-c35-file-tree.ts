export const changes = [
  ['src/boards/restore.ts', 'return cache.get(id)', 'const board = await load(id)\nreturn cache.get(board.id)'],
  ['src/boards/restore_test.go', '', 'func TestRestore(t *testing.T) {\n  checkSnapshot(t)\n}'],
  ['tools/replay.py', 'replay(snapshot)', ''],
  ['tools/verify.sh', 'go test ./...', 'go test -race ./...', 'tools/check.sh'],
  ['schema/board.cue', 'revision: int', 'revision: uint'],
  ['BUILD.bazel', 'srcs = ["check.sh"]', 'srcs = ["verify.sh"]'],
  ['pipeline.yaml', 'timeout: 30', 'timeout: 60'],
  ['README.md', '', 'Run tools/verify.sh before publishing.'],
  ['Dockerfile', 'COPY tools/check.sh /bin/', 'COPY tools/verify.sh /bin/'],
]

export const repository = Array.from({ length: 100 }, (_, i) =>
  ['board', 'snapshot', 'session', 'event', 'player'].flatMap(entity =>
    ['store', 'handler', 'store_test', 'handler_test'].map(unit =>
      [`services/region-${String(i + 1).padStart(3, '0')}/${entity}/${unit}.go`, '', 'package ' + entity]))).flat()

const path = 'packages/client/src/boards/history/snapshots/transport/handlers/recovery'
export const nested = [
  [path + '/restoreFromLastKnownRevision.ts', 'retry(1)', 'retry(3)'],
  ...path.split('/').map((_, i, parts) => [parts.slice(0, i + 1).join('/') + '/index.ts', '', 'export * from "./' + (parts[i + 1] || 'restoreFromLastKnownRevision') + '"']),
]
