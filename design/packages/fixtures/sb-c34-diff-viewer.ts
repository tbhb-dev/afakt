function patch(path: string, body: string) {
  return `diff --git a/${path} b/${path}
--- a/${path}
+++ b/${path}
${body}
`
}

const context = Array.from({ length: 41 }, (_, i) =>
  `   export const boardRoute${i + 1} = "/boards/${i + 1}"`).join('\n')

export function reconnect(expanded: boolean) {
  return patch('src/boards/session.ts', `${expanded ? '@@ -1,44 +1,45 @@\n' + context : '@@ -42,3 +42,4 @@'}
   function reconnect() {
-    openBoard(defaultBoard)
+    const board = lastBoard()
+    openBoard(canRead(board) ? board : defaultBoard)
   }`)
}

export const services = ['boards', 'accounts', 'events', 'sessions', 'reviews', 'tasks', 'search', 'teams', 'reports', 'exports',
  'imports', 'comments', 'labels', 'projects', 'alerts', 'feeds', 'members', 'groups', 'checks', 'runs'].flatMap(name => [
  patch(`src/${name}/client.ts`, `@@ -8,3 +8,3 @@
 export function connect() {
-  return retry("${name}", 2)
+  return retry("${name}", 5)
 }`),
  patch(`internal/${name}/retry.go`, `@@ -1,3 +1,3 @@
 package ${name}

-const retryLimit = 2
+const retryLimit = 5`.replace('\n\n', '\n \n')),
])

export const routes = patch('src/generated/routes.ts', '@@ -1,4999 +1,4999 @@\n' +
  Array.from({ length: 4999 }, (_, i) => i === 2499
    ? '-export const route2500 = "/legacy"\n+export const route2500 = "/boards"'
    : ` export const route${i + 1} = "/boards/${i + 1}"`).join('\n'))

export const metadata = ['Renamed · src/boards/restore.ts → src/boards/resume.ts',
  'Binary changed · assets/board-preview.webp']
