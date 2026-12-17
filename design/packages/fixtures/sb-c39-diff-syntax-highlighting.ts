import { routes } from './sb-c36-diff-viewer-component'

export const large = routes.replace(' export const board1 = "/boards/1"', ' export const board1 = "/boards/1" // Default board')

function change(path: string, before: string, after: string) {
  return `diff --git a/${path} b/${path}
--- a/${path}
+++ b/${path}
@@ -1 +1 @@
-${before}
+${after}
`
}

export const session = change('src/session.ts', 'const limit = 2', 'export const limit = 5 // Retry transient failures')
export const go = change('internal/session.go', 'const retryLimit = 2', 'const retryLimit = 5')
export const python = `diff --git a/jobs/retry.py b/jobs/retry.py
--- a/jobs/retry.py
+++ b/jobs/retry.py
@@ -12,3 +12,3 @@
 def schedule(job):
-    delay = 10
+    delay = 30
     return enqueue(job, queue="retry", delay=delay)
`
export const unknown = change('config/worker.policy', 'attempts < 3', 'attempts < 6')
export const mixed = [
  session,
  change('src/Retry.tsx', 'return <Button>Run</Button>', 'return <Button disabled={busy}>Retry</Button>'),
  go, python,
  change('scripts/start.sh', 'exec worker', 'exec worker --queue "retry"'),
  change('deploy/worker.yaml', 'replicas: 1', 'replicas: 3'),
  change('config/queue.json', '{"delay": 10}', '{"delay": 30}'),
  change('config/worker.cue', 'attempts: int', 'attempts: int & <=5'),
  change('README.md', '## Jobs', '## Retry failed jobs'),
  change('db/jobs.sql', 'SELECT id FROM jobs;', "SELECT id FROM jobs WHERE state = 'failed';"),
  change('BUILD.bazel', 'exports_files(["worker"])', 'exports_files(glob(["worker*"]))'),
  change('Dockerfile', 'CMD ["worker"]', 'CMD ["worker", "--retry"]'),
].join('')
