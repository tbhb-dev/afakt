import type { TreeFile } from '../../components/file-tree'

export const changes: TreeFile[] = [
  { path: 'src/boards/restore.ts', change: { status: 'Modified', added: 34, deleted: 9 } },
  { path: 'src/boards/restore.test.ts', change: { status: 'Added', added: 112, deleted: 0 } },
  { path: 'src/boards/archive.ts', change: { status: 'Deleted', added: 0, deleted: 27 } },
  { path: 'docs/guides/recovering-archived-boards.md', change: { status: 'Renamed', added: 6, deleted: 2 } },
  { path: '.github/workflows/verify.yaml', change: { status: 'Modified', added: 3, deleted: 1 } },
]

export const types = ['main.go', 'board.ts', 'migrate.py', 'schema.cue', 'BUILD.bazel',
  'pipeline.yaml', 'README.md', 'Dockerfile', 'release.sh'].map(path => ({ path }))

const modules = ['boards', 'accounts', 'billing', 'projects', 'reports', 'notifications', 'imports', 'exports', 'search', 'sessions']
const operations = ['create', 'update', 'archive', 'restore', 'delete', 'list', 'read', 'validate', 'sync', 'audit']
export const repository = modules.flatMap(module => operations.flatMap(operation =>
  Array.from({ length: 20 }, (_, i) => ({
    path: `internal/${module}/testdata/${operation}/case_${String(i + 1).padStart(2, '0')}.yaml`,
  }))))

const levels = ['services', 'gateway', 'internal', 'api', 'v2', 'projects', 'boards', 'history', 'restore']
export const deep = levels.map((_, i) => ({
  path: levels.slice(0, i + 1).join('/') + (i === levels.length - 1 ? '/restore_snapshot_test.go' : '/BUILD.bazel'),
}))
export const compacted = ['src/boards/index.ts', 'src/boards/model.ts', 'deploy/kubernetes/staging/service.yaml',
  'deploy/kubernetes/staging/ingress.yaml', 'docs/guides/setup.md'].map(path => ({ path }))
