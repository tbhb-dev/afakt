export const reconnect = `diff --git a/src/boards/session.ts b/src/boards/session.ts
--- a/src/boards/session.ts
+++ b/src/boards/session.ts
@@ -42,3 +42,4 @@
   function reconnect() {
-    openBoard(defaultBoard)
+    const board = lastBoard()
+    openBoard(canRead(board) ? board : defaultBoard)
   }
`

export const expandedPatch = reconnect.replace('@@ -42,3 +42,4 @@', `@@ -36,9 +36,10 @@
   function lastBoard() {
     return session.get("board") ?? defaultBoard
   }
 ${""}
   socket.on("ready", reconnect)
 ${""}`)

export const retry = `diff --git a/internal/boards/retry.go b/internal/boards/retry.go
--- a/internal/boards/retry.go
+++ b/internal/boards/retry.go
@@ -8,3 +8,3 @@
 func reconnect() error {
-    return retry.Open(board, 2)
+    return retry.Open(board, 5)
 }
`

export const rename = `diff --git a/src/boards/client.ts b/src/boards/session.ts
similarity index 100%
rename from src/boards/client.ts
rename to src/boards/session.ts
`

export const binary = `diff --git a/assets/board-preview.png b/assets/board-preview.png
Binary files a/assets/board-preview.png and b/assets/board-preview.png differ
`

export const routes = `diff --git a/src/generated/routes.ts b/src/generated/routes.ts
--- a/src/generated/routes.ts
+++ b/src/generated/routes.ts
@@ -1,4999 +1,4999 @@
` + Array.from({ length: 4999 }, (_, i) => i === 2499
  ? '-export const board2500 = "/archive/2500"\n+export const board2500 = "/boards/2500"'
  : ` export const board${i + 1} = "/boards/${i + 1}"`).join('\n') + '\n'

export const defaults = `diff --git a/src/boards/defaults.ts b/src/boards/defaults.ts
new file mode 100644
--- /dev/null
+++ b/src/boards/defaults.ts
@@ -0,0 +1 @@
+export const defaultBoard = "inbox"
diff --git a/src/boards/legacy.ts b/src/boards/legacy.ts
deleted file mode 100644
--- a/src/boards/legacy.ts
+++ /dev/null
@@ -1 +0,0 @@
-export const defaultBoard = "archive"
`
