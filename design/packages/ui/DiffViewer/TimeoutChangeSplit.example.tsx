// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// initialView opens the same patch side by side.
import { DiffViewer } from './DiffViewer'

const patch = `diff --git a/feed/client.go b/feed/client.go
--- a/feed/client.go
+++ b/feed/client.go
@@ -14,2 +14,2 @@ func NewClient(base string) *Client {
-		timeout: 2 * time.Second,
+		timeout: 5 * time.Second,
 		retries: 1,
`

export default function TimeoutChangeSplit() {
  return <DiffViewer patch={patch} initialView="Split" />
}
